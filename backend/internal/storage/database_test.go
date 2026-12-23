//go:build unit

package storage

import (
	"bytes"
	"crypto/rand"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

func TestDatabaseStorageMatchesKeysByDirectory(t *testing.T) {
	ctx := t.Context()
	s := NewDatabaseStorage(testutil.NewDatabaseForTest(t))

	// Every key lives under a unique root, so blobs of other tests sharing the database never show up
	root := "t" + strconv.FormatInt(time.Now().UnixNano(), 36) + "/"
	listKeys := func(prefix string) []string {
		list, err := s.List(ctx, root+prefix)
		require.NoError(t, err)
		keys := make([]string, len(list))
		for i, o := range list {
			keys[i] = strings.TrimPrefix(o.Key, root)
		}
		// The listing order follows the database collation, so the keys are compared bytewise here
		slices.Sort(keys)
		return keys
	}

	// Neighbouring keys and LIKE wildcards check that the prefix match is exact on both engines
	for _, key := range []string{"runs/a_b/1", "runs/a_b/2", "runs/a_b0/1", "runs/aXb/1", "runs/a_a/1", "runs/a_c", "other/a_b/1"} {
		require.NoError(t, s.Save(ctx, root+key, strings.NewReader("x")))
	}
	require.Equal(t, []string{"runs/a_b/1", "runs/a_b/2"}, listKeys("runs/a_b"))

	// Deleting a directory leaves every other key alone, with or without a trailing slash
	require.NoError(t, s.DeleteAll(ctx, root+"runs/a_b/"))
	require.Equal(t, []string{"other/a_b/1", "runs/aXb/1", "runs/a_a/1", "runs/a_b0/1", "runs/a_c"}, listKeys(""))
	require.NoError(t, s.DeleteAll(ctx, root))
	require.Empty(t, listKeys(""))
}

func TestDatabaseStorageReadsABlobPieceByPiece(t *testing.T) {
	ctx := t.Context()
	db := testutil.NewDatabaseForTest(t)
	s := NewDatabaseStorage(db)
	data := make([]byte, 3*blobChunk+7)
	_, _ = rand.Read(data)
	require.NoError(t, s.Save(ctx, "large", bytes.NewReader(data)))

	r, size, err := s.Open(ctx, "large")
	require.NoError(t, err)
	require.EqualValues(t, len(data), size)
	got, err := io.ReadAll(r)
	require.NoError(t, err)
	require.True(t, bytes.Equal(data, got))

	// A download that stalls at its start holds one piece rather than the whole blob, so it notices when the rest is deleted
	r, _, err = s.Open(ctx, "large")
	require.NoError(t, err)
	_, err = io.ReadFull(r, make([]byte, 10))
	require.NoError(t, err)
	require.NoError(t, s.DeleteAll(ctx, ""))
	rest, err := io.ReadAll(r)
	require.Error(t, err)
	require.Len(t, rest, blobChunk-10)

	// A blob that grows after it was opened ends at the size announced for it
	require.NoError(t, s.Save(ctx, "log", strings.NewReader("one")))
	r, _, err = s.Open(ctx, "log")
	require.NoError(t, err)
	require.NoError(t, s.Save(ctx, "log", strings.NewReader("one two")))
	got, err = io.ReadAll(r)
	require.NoError(t, err)
	require.Equal(t, "one", string(got))

	_, _, err = s.Open(ctx, "missing")
	require.ErrorIs(t, err, ErrNotExist)
}

func TestFilesystemStorageMatchesKeysByDirectory(t *testing.T) {
	ctx := t.Context()
	s, err := NewFilesystemStorage(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	for _, key := range []string{"runs/a/1", "runs/a/2", "runs/ab/1"} {
		require.NoError(t, s.Save(ctx, key, strings.NewReader("x")))
	}
	list, err := s.List(ctx, "runs/a/")
	require.NoError(t, err)
	require.Len(t, list, 2)

	// A key cannot climb out of the storage directory
	require.NoError(t, s.Save(ctx, "../../escape", strings.NewReader("x")))
	all, err := s.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, all, 4)
}

func TestPrefixUpperBound(t *testing.T) {
	upper, ok := prefixUpperBound("runs/abc")
	require.True(t, ok)
	require.Equal(t, "runs/abd", upper)

	// Trailing 0xFF bytes cannot be incremented, so the bound carries into the byte before them
	upper, ok = prefixUpperBound("a\xff\xff")
	require.True(t, ok)
	require.Equal(t, "b", upper)

	_, ok = prefixUpperBound("")
	require.False(t, ok)
	_, ok = prefixUpperBound("\xff")
	require.False(t, ok)
}
