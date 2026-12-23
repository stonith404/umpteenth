//go:build unit

package workspaces

import (
	"testing"

	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/events"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/runs"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

func TestAHandoverCannotTakeTheNewOwnerOverTheirLimits(t *testing.T) {
	m, db, _ := newTestModule(t, true)
	testutil.NewActorHostForTest(t, func(t *testing.T, host *local.Host) {
		limits, err := runs.New(runs.Dependencies{
			DB: db, Actors: host, Bus: events.NewLocalBus(), MaxConcurrentRuns: 1, MaintenanceDisabled: true,
			MaxConcurrentPerOwner: 1, MaxQueuedPerOwner: 2, MaxStoragePerOwner: 10 << 20,
		})
		require.NoError(t, err)
		m.SetOwnerLimits(limits)
	})

	owner, successor := testutil.SeedUser(t, db), testutil.SeedUser(t, db)
	theirs, offered := testutil.SeedWorkspace(t, db), testutil.SeedWorkspace(t, db)
	testutil.SeedMember(t, db, theirs, successor, "owner")
	testutil.SeedMember(t, db, offered, owner, "owner")
	testutil.SeedMember(t, db, offered, successor, "member")
	require.NoError(t, m.OfferOwnership(t.Context(), offered, successor))

	// Each workspace stays within every limit on its own
	add := func(wid, status string, storedBytes int) {
		testutil.Exec(t, db, `INSERT INTO runs (id, workspace_id, job_id, number, status, mode, trigger, playbook_version, queued_at, stored_bytes)
			VALUES ($1, $2, $3, 1, $4, 'explore', 'manual', 0, 1, $5)`, database.NewID(), wid, testutil.SeedJob(t, db, wid, "parallel"), status, storedBytes)
	}
	for _, wid := range []string{theirs, offered} {
		add(wid, "running", 0)
		add(wid, "queued", 0)
		add(wid, "queued", 0)
		add(wid, "succeeded", 6<<20)
	}

	// The refusal names the limit in the way, and the workspace keeps its owner
	for _, step := range []struct{ limit, clear string }{
		{"than the 1 allowed", "UPDATE runs SET status = 'cancelled' WHERE status = 'running'"},
		{"than the 2 allowed", "UPDATE runs SET status = 'cancelled' WHERE status = 'queued'"},
		{"10 MB of storage", "UPDATE runs SET stored_bytes = 0"},
	} {
		err := m.AcceptOwnership(t.Context(), offered, successor)
		requireCode(t, err, apperror.CodeConflict)
		require.ErrorContains(t, err, step.limit)
		require.Equal(t, principal.RoleOwner, roleOf(t, m, offered, owner))
		testutil.Exec(t, db, step.clear)
	}
	require.NoError(t, m.AcceptOwnership(t.Context(), offered, successor))
	require.Equal(t, principal.RoleOwner, roleOf(t, m, offered, successor))
}
