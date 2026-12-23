//go:build unit

package runner

import (
	"context"
	"database/sql"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// deletedRunStore is the store of a run whose row is gone
type deletedRunStore struct{ RunStore }

func (deletedRunStore) Heartbeat(context.Context, string) (bool, error) { return false, sql.ErrNoRows }

func TestARunWhoseWorkspaceWasDeletedStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &Runner{d: Deps{Runs: deletedRunStore{}}}
		runCtx, cancel := context.WithCancelCause(t.Context())
		go r.heartbeat(t.Context(), "run", cancel)

		time.Sleep(heartbeatInterval)
		synctest.Wait()
		require.ErrorIs(t, context.Cause(runCtx), errCancelled)
	})
}
