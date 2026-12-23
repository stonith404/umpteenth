//go:build unit

package sandbox

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArchiveDirBoundsATamperedArchive(t *testing.T) {
	stopped := make(chan struct{})
	endless := func(ctx context.Context, _ []string, stdout, _ io.Writer) (int, error) {
		defer close(stopped)
		for {
			if _, err := stdout.Write(make([]byte, 512)); err != nil {
				return -1, err
			}
		}
	}

	// ump runs as the agent, which can make it print without end instead of stopping at the limit
	rc, err := ArchiveDir(t.Context(), nil, "/ump/outputs", 2048, endless)
	require.NoError(t, err)
	n, err := io.Copy(io.Discard, rc)
	assert.ErrorIs(t, err, ErrOutputTooLarge)
	assert.EqualValues(t, 2048, n)
	<-stopped
}
