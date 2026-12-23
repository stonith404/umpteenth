package kubernetes

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// PutFiles writes files through `ump files put`, which creates missing parents owned by the file's owner and leaves existing ones unchanged
func (s *podSandbox) PutFiles(ctx context.Context, files []sandbox.File) error {
	if len(files) == 0 {
		return nil
	}

	// Build the archive in memory, validating every path before touching the sandbox
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	now := time.Now()
	for _, f := range files {
		p := path.Clean(f.Path)
		if !path.IsAbs(p) || p == "/" {
			return fmt.Errorf("invalid sandbox file path %q", f.Path)
		}
		uid := f.Owner.UID()
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     strings.TrimPrefix(p, "/"),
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

	// ump runs as root, which the pod keeps just the capabilities for
	stderr := &sandbox.CappedBuffer{Max: sandbox.MaxUmpStderr}
	code, err := s.run(ctx, []string{bootstrapUmp, "files", "put"}, &buf, io.Discard, stderr)
	if err != nil {
		return s.translate(ctx, fmt.Errorf("failed to write files: %w", err))
	}
	if code != 0 {
		return fmt.Errorf("failed to write files: %s", stderr.Message(code))
	}
	return nil
}

// ReadFile reads a regular file, following symlinks, and fails with ErrOutputTooLarge when it is larger than max bytes
func (s *podSandbox) ReadFile(ctx context.Context, p string, max int64) ([]byte, error) {
	if max <= 0 {
		return nil, errors.New("ReadFile needs a positive size limit")
	}
	p = path.Clean(p)
	if !path.IsAbs(p) {
		return nil, fmt.Errorf("invalid sandbox path %q", p)
	}

	out := &sandbox.CappedBuffer{Max: int(max) + 1}
	stderr := &sandbox.CappedBuffer{Max: sandbox.MaxUmpStderr}
	code, err := s.run(ctx, []string{bootstrapUmp, "files", "read", "--max", strconv.FormatInt(max, 10), p}, nil, out, stderr)
	if err != nil {
		return nil, s.translate(ctx, fmt.Errorf("failed to read %s: %w", p, err))
	}
	if err := sandbox.FilesError(p, code, stderr); err != nil {
		return nil, err
	}
	if int64(len(out.Bytes())) > max {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes", sandbox.ErrOutputTooLarge, p, max)
	}
	return out.Bytes(), nil
}

// Archive streams a directory as a tar whose entry names are relative to that directory
// Reading fails with ErrOutputTooLarge once the archive grows beyond max bytes
func (s *podSandbox) Archive(ctx context.Context, dir string, max int64) (io.ReadCloser, error) {
	uid := strconv.Itoa(s.agentUser.UID())
	cmd := []string{bootstrapUmp, "files", "archive", "--user", uid + ":" + uid}
	return sandbox.ArchiveDir(ctx, cmd, dir, max, func(ctx context.Context, cmd []string, stdout, stderr io.Writer) (int, error) {
		code, err := s.run(ctx, cmd, nil, stdout, stderr)
		if err != nil {
			err = s.translate(ctx, err)
		}
		return code, err
	})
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
