//go:build unit

package runs

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/events"
	"github.com/stonith404/umpteenth/backend/internal/runner"
	"github.com/stonith404/umpteenth/backend/internal/storage"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

// newSlotsFixture returns a module whose runs stay queued, since it has no runner, so a test sees which of them were granted a slot
func newSlotsFixture(t *testing.T, perOwner int) (m *Module, db *database.DB, slot func(runID string) string) {
	t.Helper()
	db = testutil.NewDatabaseForTest(t)
	testutil.NewActorHostForTest(t, func(t *testing.T, host *local.Host) {
		var err error
		m, err = New(Dependencies{DB: db, Actors: host, Bus: events.NewLocalBus(), MaxConcurrentRuns: 1, MaxConcurrentPerOwner: perOwner, MaintenanceDisabled: true})
		require.NoError(t, err)
	})
	slot = func(runID string) string {
		run, err := m.queries.GetRunUnscoped(t.Context(), runID)
		require.NoError(t, err)
		return run.SlotState
	}
	return m, db, slot
}

func TestRunsOfOneOwnerShareTheirSlotsOverAllWorkspaces(t *testing.T) {
	m, db, slot := newSlotsFixture(t, 2)
	ctx := t.Context()

	// One person owns two workspaces and is a mere member of a third, which belongs to someone else
	owner, other := testutil.SeedUser(t, db), testutil.SeedUser(t, db)
	first, second, foreign := testutil.SeedWorkspace(t, db), testutil.SeedWorkspace(t, db), testutil.SeedWorkspace(t, db)
	testutil.SeedMember(t, db, first, owner, "owner")
	testutil.SeedMember(t, db, second, owner, "owner")
	testutil.SeedMember(t, db, foreign, other, "owner")
	testutil.SeedMember(t, db, foreign, owner, "member")
	firstJob, secondJob, foreignJob := testutil.SeedJob(t, db, first, "parallel"), testutil.SeedJob(t, db, second, "parallel"), testutil.SeedJob(t, db, foreign, "parallel")

	running := seedRun(t, db, first, firstJob, 1, runner.StatusRunning, new(database.Now()), nil)
	a := seedRun(t, db, first, firstJob, 2, runner.StatusQueued, nil, nil)
	b := seedRun(t, db, second, secondJob, 1, runner.StatusQueued, nil, nil)
	c := seedRun(t, db, first, firstJob, 3, runner.StatusQueued, nil, nil)
	elsewhere := seedRun(t, db, foreign, foreignJob, 1, runner.StatusQueued, nil, nil)
	unsubmitted := seedRun(t, db, first, firstJob, 4, runner.StatusQueued, nil, nil)
	for i, id := range []string{a, b, c, elsewhere, unsubmitted} {
		testutil.Exec(t, db, "UPDATE runs SET queued_at = $1 WHERE id = $2", i, id)
	}

	// The running run and the first submitted one take both slots, while the other person's run isn't held up
	for _, id := range []string{a, b, c, elsewhere, a} {
		require.NoError(t, m.Submit(ctx, id))
	}
	assert.Equal(t, []string{"granted", "waiting", "waiting", "granted"}, []string{slot(a), slot(b), slot(c), slot(elsewhere)})

	// A finished run passes its slot to the one waiting longest, even in another workspace, and never to one that still waits for its job
	testutil.Exec(t, db, "UPDATE runs SET status = 'succeeded' WHERE id = $1", running)
	m.RunFinished(ctx, runner.Run{WorkspaceID: first}, runner.Final{})
	assert.Equal(t, []string{"granted", "waiting", ""}, []string{slot(b), slot(c), slot(unsubmitted)})

	// Without the limit, the reconciler starts what still waits
	m.deps.MaxConcurrentPerOwner = 0
	require.NoError(t, m.reconcile(ctx))
	assert.Equal(t, "granted", slot(c))
	assert.Empty(t, slot(unsubmitted))
}

func TestRunsSubmittedAtOnceNeverExceedTheOwnersSlots(t *testing.T) {
	m, db, slot := newSlotsFixture(t, 2)
	wid := testutil.SeedWorkspace(t, db)
	job := testutil.SeedJob(t, db, wid, "parallel")
	ids := make([]string, 12)
	for i := range ids {
		ids[i] = seedRun(t, db, wid, job, int64(i+1), runner.StatusQueued, nil, nil)
	}

	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() { assert.NoError(t, m.Submit(t.Context(), id)) })
	}
	wg.Wait()

	granted := 0
	for _, id := range ids {
		if slot(id) == "granted" {
			granted++
		}
	}
	assert.Equal(t, 2, granted)
}

func TestSubmittingAWaitingRunAgainGrantsNothing(t *testing.T) {
	m, db, slot := newSlotsFixture(t, 1)
	wid := testutil.SeedWorkspace(t, db)
	job := testutil.SeedJob(t, db, wid, "parallel")
	first := seedRun(t, db, wid, job, 1, runner.StatusQueued, nil, nil)
	second := seedRun(t, db, wid, job, 2, runner.StatusQueued, nil, nil)
	require.NoError(t, m.Submit(t.Context(), first))
	require.NoError(t, m.Submit(t.Context(), second))

	// A job resubmits all its waiting runs on every turn, so only the first submission may go through the owner's slots
	m.deps.MaxConcurrentPerOwner = 2
	require.NoError(t, m.Submit(t.Context(), second))
	assert.Equal(t, "waiting", slot(second))
	require.NoError(t, m.reconcile(t.Context()))
	assert.Equal(t, "granted", slot(second))
}

func TestRunsBeyondTheOwnersQueueAreRefused(t *testing.T) {
	m, db, _ := newSlotsFixture(t, 1)
	m.deps.MaxQueuedPerOwner = 2
	owner := testutil.SeedUser(t, db)
	first, second, foreign := testutil.SeedWorkspace(t, db), testutil.SeedWorkspace(t, db), testutil.SeedWorkspace(t, db)
	testutil.SeedMember(t, db, first, owner, "owner")
	testutil.SeedMember(t, db, second, owner, "owner")
	seedRun(t, db, first, testutil.SeedJob(t, db, first, "parallel"), 1, runner.StatusQueued, nil, nil)
	require.NoError(t, m.CheckTrigger(t.Context(), first))

	// The limit counts over all workspaces of the owner, and other owners keep their own queue
	seedRun(t, db, second, testutil.SeedJob(t, db, second, "parallel"), 1, runner.StatusQueued, nil, nil)
	assert.True(t, apperror.IsCode(m.CheckTrigger(t.Context(), first), apperror.CodeRateLimited))
	require.NoError(t, m.CheckTrigger(t.Context(), foreign))
}

func TestRunsStopOnceEveryMemberIsDeactivated(t *testing.T) {
	m, db, _ := newSlotsFixture(t, 0)
	ctx := t.Context()
	owner, member := testutil.SeedUser(t, db), testutil.SeedUser(t, db)
	wid := testutil.SeedWorkspace(t, db)
	testutil.SeedMember(t, db, wid, owner, "owner")
	testutil.SeedMember(t, db, wid, member, "member")
	job := testutil.SeedJob(t, db, wid, "parallel")
	queued := seedRun(t, db, wid, job, 1, runner.StatusQueued, nil, nil)
	running := seedRun(t, db, wid, job, 2, runner.StatusRunning, new(database.Now()), nil)

	// A team's jobs outlive the account of the person who set up the workspace
	testutil.Exec(t, db, "UPDATE users SET disabled_at = 1 WHERE id = $1", owner)
	require.NoError(t, m.CheckTrigger(ctx, wid))
	require.NoError(t, m.reconcile(ctx))
	run, err := m.queries.GetRunUnscoped(ctx, queued)
	require.NoError(t, err)
	assert.Equal(t, runner.StatusQueued, run.Status)

	// Without anyone left, nothing new starts, and what is waiting or running is cancelled
	testutil.Exec(t, db, "UPDATE users SET disabled_at = 1 WHERE id = $1", member)
	assert.True(t, apperror.IsCode(m.CheckTrigger(ctx, wid), apperror.CodeConflict))
	require.NoError(t, m.reconcile(ctx))
	run, err = m.queries.GetRunUnscoped(ctx, queued)
	require.NoError(t, err)
	assert.Equal(t, runner.StatusCancelled, run.Status)
	require.NoError(t, m.WaitCancel(ctx, running))
}

func TestRunsStopOnceTheirOwnerIsOutOfStorage(t *testing.T) {
	m, db, _ := newSlotsFixture(t, 0)
	ctx := t.Context()
	m.deps.Storage = storage.NewDatabaseStorage(db)
	m.deps.RetentionDays = func(context.Context, string) int { return 1 }
	owner := testutil.SeedUser(t, db)
	first, second := testutil.SeedWorkspace(t, db), testutil.SeedWorkspace(t, db)
	testutil.SeedMember(t, db, first, owner, "owner")
	testutil.SeedMember(t, db, second, owner, "owner")
	job := testutil.SeedJob(t, db, first, "parallel")
	run := seedRun(t, db, first, job, 1, runner.StatusSucceeded, nil, new(database.Now()))

	// A finished run counts with its files and its events
	m.deps.MaxStoragePerOwner = 1 << 20
	seedEvents(t, db, run, 1, 10)
	require.NoError(t, m.deps.Storage.Save(ctx, "runs/"+run+"/artifacts/report.csv", bytes.NewReader(make([]byte, 1<<20-20))))
	require.NoError(t, m.CheckTrigger(ctx, second))
	m.RunFinished(ctx, runner.Run{ID: run, WorkspaceID: first}, runner.Final{})

	// The limit holds for every workspace of the owner and nobody else's
	assert.True(t, apperror.IsCode(m.CheckTrigger(ctx, second), apperror.CodeConflict))
	require.NoError(t, m.CheckTrigger(ctx, testutil.SeedWorkspace(t, db)))

	// Pruning the run makes room again
	testutil.Exec(t, db, "UPDATE runs SET finished_at = $1 WHERE id = $2", time.Now().AddDate(0, 0, -2).UnixMilli(), run)
	require.NoError(t, m.prune(ctx))
	require.NoError(t, m.CheckTrigger(ctx, second))
}

func TestWhatARunItselfHoldsCountsAsStorage(t *testing.T) {
	m, db, _ := newSlotsFixture(t, 0)
	ctx := t.Context()
	m.deps.Storage = storage.NewDatabaseStorage(db)
	m.deps.RetentionDays = func(context.Context, string) int { return 1 }
	m.deps.MaxStoragePerOwner = 1 << 20
	wid := testutil.SeedWorkspace(t, db)
	job := testutil.SeedJob(t, db, wid, "skip")
	stored := func(id string) int64 {
		run, err := m.queries.GetRunUnscoped(ctx, id)
		require.NoError(t, err)
		return run.StoredBytes
	}

	// A skipped run never executes, so its input counts from the start
	skipped, err := m.Create(ctx, NewRun{WorkspaceID: wid, JobID: job, Number: 1, Mode: "explore", Trigger: TriggerAPI, Status: runner.StatusSkipped, Input: []byte(`"ü"`), Instructions: "now"})
	require.NoError(t, err)
	assert.EqualValues(t, 7, stored(skipped))

	// A finished run adds its events, outputs and summary, in bytes rather than characters
	finished, err := m.Create(ctx, NewRun{WorkspaceID: wid, JobID: job, Number: 2, Mode: "explore", Trigger: TriggerAPI, Status: runner.StatusQueued, Input: []byte(`"ü"`)})
	require.NoError(t, err)
	testutil.Exec(t, db, "INSERT INTO run_events (run_id, seq, ts, type, payload) VALUES ($1, 1, 1, 'log', $2)", finished, `"üü"`)
	ok, err := m.store.Finish(ctx, finished, runner.Final{Status: runner.StatusSucceeded, Summary: "ü", Outputs: []byte(`{"a":"` + strings.Repeat("ü", 1<<19) + `"}`)})
	require.NoError(t, err)
	require.True(t, ok)
	m.RunFinished(ctx, runner.Run{ID: finished, WorkspaceID: wid}, runner.Final{})
	assert.EqualValues(t, 4+6+2+1<<20+8, stored(finished))
	assert.True(t, apperror.IsCode(m.CheckTrigger(ctx, wid), apperror.CodeConflict))

	// Retention only takes the events, so the rest still counts until the run is deleted
	testutil.Exec(t, db, "UPDATE runs SET finished_at = $1", time.Now().AddDate(0, 0, -2).UnixMilli())
	require.NoError(t, m.prune(ctx))
	assert.EqualValues(t, 4+2+1<<20+8, stored(finished))
	assert.EqualValues(t, 7, stored(skipped))
	require.NoError(t, m.Delete(ctx, wid, finished))
	require.NoError(t, m.CheckTrigger(ctx, wid))
}

func TestStateAndPlaybooksOfExistingJobsCountAsStorage(t *testing.T) {
	m, db, _ := newSlotsFixture(t, 0)
	ctx := t.Context()
	m.deps.MaxStoragePerOwner = 1 << 20
	wid := testutil.SeedWorkspace(t, db)
	job := testutil.SeedJob(t, db, wid, "skip")

	// Half of the storage each, in bytes rather than characters
	half := strings.Repeat("ü", 1<<18)
	testutil.Exec(t, db, "INSERT INTO job_state (job_id, key, value, updated_at) VALUES ($1, 'k', $2, 0)", job, half)
	require.NoError(t, m.CheckTrigger(ctx, wid))
	testutil.Exec(t, db, "INSERT INTO playbook_versions (job_id, version, content, author, created_at) VALUES ($1, 1, $2, 'rollback', 0)", job, half)
	assert.True(t, apperror.IsCode(m.CheckTrigger(ctx, wid), apperror.CodeConflict))

	// Jobs deleted before their data went with them can't hold the owner's storage forever
	testutil.Exec(t, db, "UPDATE jobs SET archived_at = 1 WHERE id = $1", job)
	require.NoError(t, m.CheckTrigger(ctx, wid))
}
