package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/distribution/reference"
	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/builtin/taskpool"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/images/imagesdb"
	"github.com/stonith404/umpteenth/backend/internal/playbook"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
	"github.com/stonith404/umpteenth/backend/internal/sandbox/dockerfile"
	"github.com/stonith404/umpteenth/backend/internal/storage"
)

// queueBuild requests a build that a run or reflection needs and reports whether it was queued
// While the owner's other builds take up the limit it only waits a moment, since the caller must look for an image that got ready meanwhile before it asks again
func (m *Module) queueBuild(ctx context.Context, jobID, dockerfile string) (bool, error) {
	_, err := m.requestBuild(ctx, jobID, dockerfile)
	if !apperror.IsCode(err, apperror.CodeRateLimited) {
		return err == nil, err
	}
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-time.After(waitPoll):
		return false, nil
	}
}

// requestBuild creates an image row for the Dockerfile and submits its build task, which anyone in the workspace can ask for at will
// It returns the unfinished build of the same Dockerfile instead of queueing another, and refuses more than maxUnfinishedBuilds of one workspace owner, so nobody floods the build queue all replicas share
func (m *Module) requestBuild(ctx context.Context, jobID, dockerfile string) (string, error) {
	hash := playbook.HashDockerfile(dockerfile)
	id := database.NewID()
	reused := false
	var unfinished []imagesdb.Image
	err := m.deps.DB.InTx(ctx, func(tx *database.Tx) error {
		q := imagesdb.New(tx)

		// Concurrent requests of one owner take turns, so each one counts the builds the others queued
		err := q.LockOwnerBuilds(ctx, jobID)
		if err != nil {
			return err
		}

		// A build of the same Dockerfile that is still making progress already does what was asked
		now := database.Now()
		latest, err := q.LatestImageForHash(ctx, imagesdb.LatestImageForHashParams{JobID: jobID, DockerfileHash: hash})
		if err == nil && (latest.Status == StatusQueued || latest.Status == StatusBuilding) && !isStale(latest, now) {
			id, reused = latest.ID, true
			return nil
		} else if err != nil && !database.IsNotFound(err) {
			return err
		}

		// Builds that lost their task hold no place in the queue, so they don't count
		// A queued build may just have a long queue ahead of it, so it counts for longer than one that started
		unfinished, err = q.UnfinishedOwnerBuilds(ctx, imagesdb.UnfinishedOwnerBuildsParams{JobID: jobID, StartedSince: new(now - staleAfter.Milliseconds()), QueuedSince: now - (24 * time.Hour).Milliseconds()})
		if err != nil {
			return err
		}
		if len(unfinished) >= maxUnfinishedBuilds {
			return apperror.New(apperror.CodeRateLimited, http.StatusTooManyRequests, fmt.Sprintf("The owner of this workspace already has %d image builds in progress, try again once one of them finished", maxUnfinishedBuilds))
		}
		return q.CreateImage(ctx, imagesdb.CreateImageParams{ID: id, JobID: jobID, DockerfileHash: hash, Dockerfile: dockerfile, CreatedAt: now})
	})
	if apperror.IsCode(err, apperror.CodeRateLimited) {
		// A queued build that lost its task would otherwise take up the limit for a day, and nothing happens to one that still has it
		for _, img := range unfinished {
			if isStale(img, database.Now()) {
				err = errors.Join(err, m.enqueue(ctx, img.ID))
			}
		}
	}
	if err != nil {
		return "", err
	}
	if !reused {
		err = m.submit(ctx, id)
		if err != nil {
			return "", err
		}
	}
	return id, nil
}

// submit submits the build task of a new image row
func (m *Module) submit(ctx context.Context, id string) error {
	// A row without a build task would stay queued, so it is removed and the next caller queues a fresh build
	err := m.enqueue(ctx, id)
	if err != nil {
		delErr := m.queries.DeleteImage(context.WithoutCancel(ctx), id)
		if delErr != nil {
			slog.WarnContext(ctx, "Failed to remove an image whose build could not be queued", slog.String("image", id), slog.Any("error", delErr))
		}
		return err
	}
	return nil
}

// enqueue submits a build task under the image's ID as its key, so it is a no-op while an earlier task of the image is still pending or running
func (m *Module) enqueue(ctx context.Context, id string) error {
	_, err := m.pool.Submit(ctx, buildTask{ImageID: id}, taskpool.WithTaskKey(id), taskpool.WithRequiredCapability(builderCapability))
	if err != nil {
		return fmt.Errorf("failed to queue image build: %w", err)
	}
	return nil
}

// requeue submits the build task of an unfinished image again
func (m *Module) requeue(ctx context.Context, img imagesdb.Image) error {
	slog.WarnContext(ctx, "Requeueing an image build that stopped making progress", slog.String("image", img.ID), slog.String("status", img.Status))
	return m.enqueue(ctx, img.ID)
}

// isStale reports whether a queued or building image went longer without progress than any build may take
func isStale(img imagesdb.Image, now int64) bool {
	since := img.CreatedAt
	if img.StartedAt != nil {
		since = *img.StartedAt
	}
	return now-since > staleAfter.Milliseconds()
}

type buildTask struct {
	ImageID string `json:"imageId"`
}

func (m *Module) handleBuild(ctx context.Context, task taskpool.Task) error {
	var t buildTask
	err := task.Decode(&t)
	if err != nil {
		return err
	}
	img, err := m.queries.GetImage(ctx, t.ImageID)
	if database.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if img.Status == StatusReady || img.Status == StatusFailed {
		return nil
	}

	return m.build(ctx, img)
}

// build pins the base image, runs the build and records the result
// It only returns an error for an interrupted build, which the taskpool retries, since a failed build is recorded on the image
func (m *Module) build(ctx context.Context, img imagesdb.Image) error {
	logKey := "images/" + img.ID + "/build.log"
	logs := newBuildLog(ctx, m.deps.Storage, logKey)
	defer logs.Close()
	// Registry validation and digest resolution share the execution deadline so a stalled registry cannot retain the sole build slot
	buildCtx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	workspaceID, err := m.queries.GetImageWorkspace(buildCtx, img.ID)
	if err != nil {
		return err
	}

	// A Dockerfile that would make the builder fetch outside the egress proxy fails before anything is pulled
	checkErr := m.checkDockerfile(buildCtx, img.Dockerfile, img.JobID)

	// Pinning FROM to a digest makes every replica build the same image
	dockerfile, baseDigest := img.Dockerfile, img.BaseDigest
	if baseDigest == nil && checkErr == nil {
		if ref := firstFrom(dockerfile); ref != "" && !strings.Contains(ref, "@") {
			fmt.Fprintf(logs, "Resolving base image %s\n", ref)
			digest, err := m.deps.Builder.ResolveDigest(buildCtx, ref)
			if err == nil && digest != "" {
				baseDigest = &digest
			} else if err != nil {
				fmt.Fprintf(logs, "Could not pin the base image, building from the tag: %v\n", err)
			}
		}
	}
	if baseDigest != nil {
		dockerfile = pinFrom(dockerfile, *baseDigest)
	}

	err = m.queries.MarkBuilding(ctx, imagesdb.MarkBuildingParams{ID: img.ID, StartedAt: new(database.Now()), BaseDigest: baseDigest, LogKey: &logKey})
	if err != nil {
		return err
	}

	built, err := sandbox.Image{}, checkErr
	if err == nil {
		built, err = m.buildWithProxy(buildCtx, sandbox.BuildSpec{
			WorkspaceID:  workspaceID,
			Dockerfile:   dockerfile,
			Tag:          m.tag(img),
			Push:         m.deps.Registry != "",
			Logs:         logs,
			Timeout:      buildTimeout,
			MaxSizeBytes: maxImageBytes,
		})
	}

	// A build interrupted by a shutdown or an actor halt says nothing about the Dockerfile, so the taskpool retries it instead of failing the image for good
	if err != nil && (ctx.Err() != nil || errors.Is(err, actor.ErrActorHalted)) {
		fmt.Fprintf(logs, "\nBuild interrupted, it will be retried: %v\n", err)
		logs.Close()
		return fmt.Errorf("image build interrupted: %w", err)
	}

	// The log is saved before the terminal status, so whoever sees the result can also read the complete log
	if err != nil {
		fmt.Fprintf(logs, "\nBuild failed: %v\n", err)
		logs.Close()
		markErr := m.queries.MarkFailed(context.WithoutCancel(ctx), imagesdb.MarkFailedParams{ID: img.ID, Error: new(err.Error()), FinishedAt: new(database.Now())})
		if markErr != nil {
			slog.ErrorContext(ctx, "Failed to record a failed image build", slog.String("image", img.ID), slog.Any("error", markErr))
		}
		return nil
	}
	fmt.Fprintf(logs, "\nBuilt %s (%d MB)\n", built.Ref, built.SizeBytes>>20)
	logs.Close()

	// The image exists now, so its status is recorded even when the task is being stopped
	return m.queries.MarkReady(context.WithoutCancel(ctx), imagesdb.MarkReadyParams{ID: img.ID, Ref: &built.Ref, Digest: nilIfEmpty(built.Digest), SizeBytes: &built.SizeBytes, FinishedAt: new(database.Now())})
}

// tag names one build, so a rebuild of the same Dockerfile never repoints a tag that runs or other replicas already rely on
func (m *Module) tag(img imagesdb.Image) string {
	name := "umpteenth/job-" + img.JobID
	if m.deps.Registry != "" {
		name = strings.TrimRight(m.deps.Registry, "/") + "/job-" + img.JobID
	}
	id := strings.ReplaceAll(img.ID, "-", "")
	return name + ":" + img.DockerfileHash[:16] + "-" + id[len(id)-12:]
}

// buildLog buffers build output and saves it to FileStorage periodically, so any replica can show a live log
type buildLog struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	storage storage.FileStorage
	key     string
	ctx     context.Context
	stop    chan struct{}
	done    chan struct{}
	closed  sync.Once

	// writes counts Write calls and flushed is the count the last save saw, so an unchanged log is not uploaded again
	writes  uint64
	flushed uint64
}

func newBuildLog(ctx context.Context, s storage.FileStorage, key string) *buildLog {
	l := &buildLog{storage: s, key: key, ctx: context.WithoutCancel(ctx), stop: make(chan struct{}), done: make(chan struct{})}
	go l.loop()
	return l
}

func (l *buildLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.writes++
	// Very long logs keep their end, which is where build errors are
	if l.buf.Len() > 4<<20 {
		tail := append([]byte("[… earlier output omitted …]\n"), l.buf.Bytes()[l.buf.Len()-(2<<20):]...)
		l.buf.Reset()
		l.buf.Write(tail)
	}
	return l.buf.Write(p)
}

func (l *buildLog) loop() {
	defer close(l.done)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			l.flush()
			return
		case <-ticker.C:
			l.flush()
		}
	}
}

func (l *buildLog) flush() {
	// Nothing new was written since the last save, so there is nothing to upload
	l.mu.Lock()
	if l.writes == l.flushed {
		l.mu.Unlock()
		return
	}
	data := append([]byte(nil), l.buf.Bytes()...)
	writes := l.writes
	l.mu.Unlock()

	// A failed save is retried on the next tick, since the count only advances once the log is stored
	err := l.storage.Save(l.ctx, l.key, bytes.NewReader(data))
	if err != nil {
		slog.WarnContext(l.ctx, "Failed to save an image build log", slog.String("key", l.key), slog.Any("error", err))
		return
	}
	l.mu.Lock()
	l.flushed = writes
	l.mu.Unlock()
}

// Close saves the final log and stops the periodic saves; it is safe to call more than once
func (l *buildLog) Close() {
	l.closed.Do(func() {
		close(l.stop)
		<-l.done
	})
}

// checkDockerfile refuses what the builder would fetch itself instead of through the egress proxy: ADD sources, and images on registries Umpteenth itself may not reach
func (m *Module) checkDockerfile(ctx context.Context, text string, jobID ...string) error {
	err := dockerfile.Check(text)
	if err != nil {
		return err
	}

	// The first FROM is what base image pinning pulls, so it is vetted along with every image the builder pulls
	bases, err := dockerfile.BaseImages(text)
	if err != nil {
		return err
	}
	copies, err := dockerfile.CopyImages(text)
	if err != nil {
		return err
	}
	refs := append([]string{firstFrom(text)}, copies...)
	for _, base := range bases {
		refs = append(refs, base.Ref)
	}

	// The configured registry is the operator's choice, and may well sit on a private network
	own := registryDomain(strings.TrimRight(m.deps.Registry, "/") + "/umpteenth-registry-scope")
	for _, ref := range refs {
		domain := registryDomain(ref)
		if domain == "" {
			continue
		}
		if domain == own {
			id := ""
			if len(jobID) > 0 {
				id = jobID[0]
			}
			if err := sandbox.CheckRegistrySource(ref, m.deps.Registry, id, m.deps.DefaultImage); err != nil {
				return err
			}
			continue
		}
		if m.deps.Egress == nil {
			continue
		}
		err := m.deps.Egress.CheckURL(ctx, "dockerfile", "https://"+domain)
		if err != nil {
			return fmt.Errorf("image %s is on a registry Umpteenth may not reach: %w", ref, err)
		}
	}
	return nil
}

// registryDomain returns the registry host of an image reference such as ghcr.io/acme/tool:1, or of a registry setting such as https://ghcr.io/acme/jobs
func registryDomain(ref string) string {
	ref = strings.TrimPrefix(strings.TrimPrefix(ref, "https://"), "http://")
	named, err := reference.ParseNormalizedNamed(strings.TrimRight(ref, "/"))
	if err != nil {
		return ""
	}
	return reference.Domain(named)
}

// fromLine matches a FROM instruction and captures its image
var fromLine = regexp.MustCompile(`(?im)^\s*FROM\s+(?:--platform=\S+\s+)?(\S+)`)

// firstFrom returns the image of the first FROM instruction
func firstFrom(dockerfile string) string {
	match := fromLine.FindStringSubmatch(dockerfile)
	if match == nil {
		return ""
	}
	return match[1]
}

// pinFrom appends the resolved digest to the image of the first FROM, unless that image names a digest already
func pinFrom(dockerfile, digest string) string {
	loc := fromLine.FindStringSubmatchIndex(dockerfile)
	if loc == nil || strings.Contains(dockerfile[loc[2]:loc[3]], "@") {
		return dockerfile
	}
	return dockerfile[:loc[3]] + "@" + digest + dockerfile[loc[3]:]
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
