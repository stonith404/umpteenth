//go:build unit

package playbook

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

type anyJob struct{}

func (anyJob) JobExists(context.Context, string, string) error { return nil }

func TestPeopleSaveNoVersionsWithoutStorage(t *testing.T) {
	db := testutil.NewDatabaseForTest(t)
	wid := testutil.SeedWorkspace(t, db)
	jobID := testutil.SeedJob(t, db, wid, "skip")
	ctx := principal.WithPrincipal(t.Context(), principal.Principal{WorkspaceID: wid})
	m := New(Dependencies{DB: db, Jobs: anyJob{}, CheckStorage: func(context.Context, string) error { return apperror.Conflict("out of storage") }})

	_, err := m.rollback(ctx, &rollbackInput{ID: jobID})
	assert.True(t, apperror.IsCode(err, apperror.CodeConflict), err)
	_, err = m.update(ctx, &updateInput{ID: jobID})
	assert.True(t, apperror.IsCode(err, apperror.CodeConflict), err)

	version, _, err := m.Current(ctx, jobID)
	require.NoError(t, err)
	assert.Zero(t, version)
}
