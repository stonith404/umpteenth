//go:build unit

package runner

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/sandbox"
	"github.com/stonith404/umpteenth/backend/internal/storage"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

// archiveSandbox is a sandbox whose archives are whatever the agent made of them
type archiveSandbox struct {
	sandbox.Sandbox
	archive []byte
}

func (s archiveSandbox) Archive(context.Context, string, int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.archive)), nil
}

// sparseArchive is an archive of a few blocks whose only file unpacks to size zeros
func sparseArchive(t *testing.T, name string, size int64) []byte {
	t.Helper()
	var records string
	for _, kv := range []string{fmt.Sprintf("GNU.sparse.size=%d", size), "GNU.sparse.numblocks=1", fmt.Sprintf("GNU.sparse.map=%d,0", size)} {
		// Each record starts with its own length, which has two digits here
		records += fmt.Sprintf("%d %s\n", len(kv)+4, kv)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	require.NoError(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "records", Size: int64(len(records))}))
	_, err := tw.Write([]byte(records))
	require.NoError(t, err)
	require.NoError(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name}))
	require.NoError(t, tw.Close())

	// The writer refuses sparse records, so the entry that holds them is turned into an extended header afterwards
	raw := buf.Bytes()
	raw[156] = tar.TypeXHeader
	copy(raw[148:156], "        ")
	sum := 0
	for _, b := range raw[:512] {
		sum += int(b)
	}
	copy(raw[148:156], fmt.Sprintf("%06o\x00 ", sum))
	return raw
}

func TestCollectingAnArchiveThatUnpacksBeyondTheLimitFails(t *testing.T) {
	store := storage.NewDatabaseStorage(testutil.NewDatabaseForTest(t))
	r := &Runner{d: Deps{Storage: store}}
	const limit = 64 << 10

	collected, err := r.collectDir(t.Context(), archiveSandbox{archive: sparseArchive(t, "small", limit)}, "/ump/outputs", "runs/a/", limit)
	require.NoError(t, err)
	require.Equal(t, []string{"small"}, collected)

	collected, err = r.collectDir(t.Context(), archiveSandbox{archive: sparseArchive(t, "large", limit+1)}, "/ump/outputs", "runs/b/", limit)
	require.ErrorIs(t, err, sandbox.ErrOutputTooLarge)
	require.Empty(t, collected)
}

func TestCollectingStopsAtTooManyEntries(t *testing.T) {
	store := storage.NewDatabaseStorage(testutil.NewDatabaseForTest(t))
	r := &Runner{d: Deps{Storage: store}}

	// Empty files and folders take up nothing of the size limit
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	require.NoError(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "folder"}))
	for i := range maxCollectedEntries {
		require.NoError(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: fmt.Sprintf("folder/%d", i)}))
	}
	require.NoError(t, tw.Close())

	collected, err := r.collectDir(t.Context(), archiveSandbox{archive: archive.Bytes()}, "/ump/outputs", "runs/a/", maxArtifactsBytes)
	require.ErrorIs(t, err, sandbox.ErrOutputTooLarge)
	require.Len(t, collected, maxCollectedEntries-1)
	stored, err := store.List(t.Context(), "runs/a")
	require.NoError(t, err)
	require.Len(t, stored, maxCollectedEntries-1)
}

func TestCollectingSkipsFilesWithInvalidNames(t *testing.T) {
	store := storage.NewDatabaseStorage(testutil.NewDatabaseForTest(t))
	r := &Runner{d: Deps{Storage: store}}
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	for _, name := range []string{"\xff/hidden", "report.csv"} {
		require.NoError(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name}))
	}
	require.NoError(t, tw.Close())

	collected, err := r.collectDir(t.Context(), archiveSandbox{archive: archive.Bytes()}, "/ump/outputs", "runs/a/", maxArtifactsBytes)
	require.ErrorContains(t, err, `"\xff/hidden"`)
	require.Equal(t, []string{"report.csv"}, collected)
}
