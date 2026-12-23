package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// Exit codes of ump files, see cmd/ump/files.go
const (
	filesExitNotExist  = 3
	filesExitTooLarge  = 4
	filesExitWrongKind = 5
)

// MaxUmpStderr caps what an ump command run by an adapter may report
const MaxUmpStderr = 16 << 10

// ArchiveDir implements Archive for an adapter whose run executes a command in the sandbox and returns its exit code
// cmd is the start of an `ump files archive` command that reads as the agent, so whatever link or mount point the agent moves in the way only leads to files it could read itself
func ArchiveDir(ctx context.Context, cmd []string, dir string, max int64, run func(ctx context.Context, cmd []string, stdout, stderr io.Writer) (int, error)) (io.ReadCloser, error) {
	if max <= 0 {
		return nil, errors.New("an archive needs a positive size limit")
	}
	dir = path.Clean(dir)
	if !path.IsAbs(dir) {
		return nil, fmt.Errorf("invalid sandbox path %q", dir)
	}

	// The stream ends with the error ump reported, or with ctx, since the agent can stop a process that runs as itself
	ctx, cancel := context.WithCancel(ctx)
	pr, pw := io.Pipe()
	go func() {
		stderr := &CappedBuffer{Max: MaxUmpStderr}
		code, err := run(ctx, append(cmd, "--max", strconv.FormatInt(max, 10), dir), &limitWriter{w: pw, max: max}, stderr)
		if err != nil {
			err = fmt.Errorf("failed to archive %s: %w", dir, err)
		} else {
			err = FilesError(dir, code, stderr)
		}
		_ = pw.CloseWithError(err)
	}()

	// A missing directory has to fail the call itself, so the first byte or the end of the stream is awaited before returning
	br := bufio.NewReader(pr)
	if _, err := br.Peek(1); err != nil {
		cancel()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("archive of %s is empty", dir)
		}
		return nil, err
	}
	return &archiveReader{Reader: br, pr: pr, cancel: cancel}, nil
}

// archiveReader stops the stream when the caller closes it early
type archiveReader struct {
	*bufio.Reader
	pr     *io.PipeReader
	cancel context.CancelFunc
}

func (r *archiveReader) Close() error {
	r.cancel()
	return r.pr.Close()
}

// FilesError maps the exit code of an ump files command to the errors of the sandbox interface
func FilesError(p string, code int, stderr *CappedBuffer) error {
	switch code {
	case 0:
		return nil
	case filesExitNotExist:
		return fmt.Errorf("%s: %w", p, fs.ErrNotExist)
	case filesExitTooLarge:
		return fmt.Errorf("%w: %s", ErrOutputTooLarge, stderr.Message(code))
	case filesExitWrongKind:
		return errors.New(stderr.Message(code))
	default:
		return fmt.Errorf("failed to read %s: %s", p, stderr.Message(code))
	}
}

// CappedBuffer keeps at most Max bytes and silently drops the rest, which callers detect by the length
// The buffer isn't embedded, since io.Copy would write past Max through its ReadFrom
type CappedBuffer struct {
	Max int
	buf bytes.Buffer
}

func (b *CappedBuffer) Write(p []byte) (int, error) {
	if room := b.Max - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (b *CappedBuffer) Bytes() []byte  { return b.buf.Bytes() }
func (b *CappedBuffer) String() string { return b.buf.String() }

// Message is what a failed ump files command reported, or its exit code when it said nothing
func (b *CappedBuffer) Message(code int) string {
	msg := strings.TrimSpace(b.String())
	msg = strings.TrimPrefix(msg, "ump files: ")
	if msg == "" {
		return "ump exited with code " + strconv.Itoa(code)
	}
	return msg
}

// limitWriter ends the pipe with ErrOutputTooLarge once more than max bytes were written
// ump keeps the limit too, but the agent can tamper with a process that runs as itself
type limitWriter struct {
	w   *io.PipeWriter
	n   int64
	max int64
}

func (l *limitWriter) Write(b []byte) (int, error) {
	if l.n+int64(len(b)) > l.max {
		err := fmt.Errorf("%w: archive is larger than %d bytes", ErrOutputTooLarge, l.max)
		_ = l.w.CloseWithError(err)
		return 0, err
	}
	n, err := l.w.Write(b)
	l.n += int64(n)
	return n, err
}
