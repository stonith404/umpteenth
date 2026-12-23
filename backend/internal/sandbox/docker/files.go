package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"

	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// maxSymlinkHops bounds symlink resolution in ReadFile
const maxSymlinkHops = 8

// PutFiles writes files through the engine's archive API, which works whether Umpteenth runs on the host or in a container
// Missing parent directories are created owned by the file's owner, while existing ones keep their mode and owner
func (s *containerSandbox) PutFiles(ctx context.Context, files []sandbox.File) error {
	if len(files) == 0 {
		return nil
	}

	// Validate every path before touching the sandbox
	paths := make([]string, len(files))
	for i, f := range files {
		p := path.Clean(f.Path)
		if !path.IsAbs(p) || p == "/" {
			return fmt.Errorf("invalid sandbox file path %q", f.Path)
		}
		paths[i] = p
	}

	// Find the parent directories that do not exist yet; once one is missing, everything below it is too
	var newDirs []tar.Header
	exists := map[string]bool{"/": true}
	now := time.Now()
	for i, f := range files {
		missing := false
		for _, dir := range ancestors(paths[i]) {
			if known, ok := exists[dir]; ok {
				missing = !known
				continue
			}
			if !missing {
				found, err := s.dirExists(ctx, dir)
				if err != nil {
					return err
				}
				missing = !found
			}
			exists[dir] = !missing
			if missing {
				uid := f.Owner.UID()
				newDirs = append(newDirs, tar.Header{Typeflag: tar.TypeDir, Name: strings.TrimPrefix(dir, "/") + "/", Mode: 0o755, Uid: uid, Gid: uid, ModTime: now})
			}
		}
	}

	// Build the archive in memory, directories first so their owners are set before the files land in them
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for i := range newDirs {
		if err := tw.WriteHeader(&newDirs[i]); err != nil {
			return err
		}
	}
	for i, f := range files {
		uid := f.Owner.UID()
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     strings.TrimPrefix(paths[i], "/"),
			Mode:     tarMode(mode),
			Uid:      uid,
			Gid:      uid,
			Size:     int64(len(f.Content)),
			ModTime:  now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(f.Content); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}

	// Without copyUIDGID the engine keeps the owners from the tar headers
	err := s.a.cli.CopyToContainer(ctx, s.id, "/", &buf, container.CopyToContainerOptions{})
	if err != nil {
		return s.translate(ctx, fmt.Errorf("failed to write files: %w", err))
	}
	return nil
}

// ReadFile reads a regular file, failing with ErrOutputTooLarge when it is larger than max bytes
func (s *containerSandbox) ReadFile(ctx context.Context, p string, max int64) ([]byte, error) {
	if max <= 0 {
		return nil, errors.New("ReadFile needs a positive size limit")
	}
	return s.readFile(ctx, p, max)
}

// readFile reads a file whose size is known to be bounded, following symlinks
func (s *containerSandbox) readFile(ctx context.Context, p string, max int64) ([]byte, error) {
	rc, stat, err := s.open(ctx, p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	if stat.Mode.IsDir() {
		return nil, fmt.Errorf("%s is a directory", p)
	}
	if stat.Size > max {
		return nil, fmt.Errorf("%w: %s is %d bytes, the limit is %d", sandbox.ErrOutputTooLarge, p, stat.Size, max)
	}

	// The engine wraps the file in a tar with a single entry
	tr := tar.NewReader(rc)
	if _, err := tr.Next(); err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", p, err)
	}
	data, err := io.ReadAll(io.LimitReader(tr, max+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", p, err)
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes", sandbox.ErrOutputTooLarge, p, max)
	}
	return data, nil
}

// Archive streams a directory as a tar whose entry names are relative to that directory
// Reading fails with ErrOutputTooLarge once the archive grows beyond max bytes
// The engine's own archive reads as root and follows a mount point the agent moved below the directory, which would hand out files of a host folder that only root may read
func (s *containerSandbox) Archive(ctx context.Context, dir string, max int64) (io.ReadCloser, error) {
	return sandbox.ArchiveDir(ctx, []string{sandbox.UmpBinary, "files", "archive"}, dir, max, func(ctx context.Context, cmd []string, stdout, stderr io.Writer) (int, error) {
		return s.run(ctx, s.agentUser, cmd, stdout, stderr)
	})
}

// open fetches a path from the engine, following symlinks the way a process in the sandbox would
func (s *containerSandbox) open(ctx context.Context, p string) (io.ReadCloser, container.PathStat, error) {
	p = path.Clean(p)
	if !path.IsAbs(p) {
		return nil, container.PathStat{}, fmt.Errorf("invalid sandbox path %q", p)
	}
	for range maxSymlinkHops {
		rc, stat, err := s.a.cli.CopyFromContainer(ctx, s.id, p)
		if err != nil {
			return nil, stat, s.translatePath(ctx, p, err)
		}
		if stat.Mode&os.ModeSymlink == 0 {
			return rc, stat, nil
		}
		_ = rc.Close()

		// The engine reports the link target resolved inside the container
		target := stat.LinkTarget
		if !path.IsAbs(target) {
			target = path.Join(path.Dir(p), target)
		}
		p = target
	}
	return nil, container.PathStat{}, fmt.Errorf("too many levels of symbolic links: %s", p)
}

// dirExists reports whether a directory exists in the sandbox, and refuses a link or a file in its place
// The engine writes files as root and follows such a link, so an image could lead them into a host folder
func (s *containerSandbox) dirExists(ctx context.Context, p string) (bool, error) {
	stat, err := s.a.cli.ContainerStatPath(ctx, s.id, p)
	if err != nil {
		err = s.translatePath(ctx, p, err)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if !stat.Mode.IsDir() {
		return false, fmt.Errorf("the image has a link or a file at %s, which has to be a plain directory", p)
	}
	return true, nil
}

// translatePath tells a missing path apart from a missing container, which the archive API both report as not found
func (s *containerSandbox) translatePath(ctx context.Context, p string, err error) error {
	if !isNotFound(err) {
		return s.translate(ctx, err)
	}
	if _, stateErr := s.detachedState(ctx); errors.Is(stateErr, sandbox.ErrSandboxGone) {
		return fmt.Errorf("%w: %w", sandbox.ErrSandboxGone, err)
	}
	return fmt.Errorf("%s: %w", p, fs.ErrNotExist)
}

// ancestors returns the directories above an absolute path, outermost first and without the root
func ancestors(p string) []string {
	var dirs []string
	for dir := path.Dir(p); dir != "/"; dir = path.Dir(dir) {
		dirs = append(dirs, dir)
	}
	slices.Reverse(dirs)
	return dirs
}

// tarMode converts a Go file mode into the Unix mode bits a tar header carries
func tarMode(m fs.FileMode) int64 {
	mode := int64(m.Perm())
	if m&fs.ModeSetuid != 0 {
		mode |= 0o4000
	}
	if m&fs.ModeSetgid != 0 {
		mode |= 0o2000
	}
	if m&fs.ModeSticky != 0 {
		mode |= 0o1000
	}
	return mode
}
