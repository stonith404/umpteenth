package runs

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/runs/runsdb"
)

// ActiveRuns counts the workspace's runs that haven't finished, which have to end before the workspace can be deleted
func (m *Module) ActiveRuns(ctx context.Context, workspaceID string) (int64, error) {
	n, err := m.queries.CountActiveRuns(ctx, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("failed to count active runs: %w", err)
	}
	return n, nil
}

// CheckHandover refuses a handover that takes the workspace's new owner over one of their limits
// It runs in the transaction that made them the owner, so that the workspace's runs and files already count as theirs
func (m *Module) CheckHandover(ctx context.Context, tx *database.Tx, workspaceID string) error {
	q := runsdb.New(tx)
	for _, limit := range []struct {
		max   int64
		used  func(ctx context.Context, workspaceID string) (int64, error)
		error string
	}{
		{int64(m.deps.MaxConcurrentPerOwner), q.CountOwnerSlots, fmt.Sprintf("With this workspace, more of your runs would execute at once than the %d allowed, wait for some to finish or cancel them first", m.deps.MaxConcurrentPerOwner)},
		{int64(m.deps.MaxQueuedPerOwner), q.CountOwnerQueuedRuns, fmt.Sprintf("With this workspace, more of your runs would wait than the %d allowed, wait for some to start or cancel them first", m.deps.MaxQueuedPerOwner)},
		{m.deps.MaxStoragePerOwner, q.SumOwnerStorage, fmt.Sprintf("With this workspace, you would use more than your %d MB of storage, delete some runs, skills or jobs first", m.deps.MaxStoragePerOwner>>20)},
	} {
		if limit.max == 0 {
			continue
		}
		used, err := limit.used(ctx, workspaceID)
		if err != nil {
			return fmt.Errorf("failed to check the limits of the new owner: %w", err)
		}
		if used > limit.max {
			return apperror.Conflict(limit.error)
		}
	}
	return nil
}

// ReleaseWorkspace deletes the events of a workspace that is about to be deleted, and returns a function that deletes the runs' files once the rows are gone
// Events go one run at a time, since a single cascade over all of them would hold SQLite's write lock long enough to fail other writers such as runner heartbeats
func (m *Module) ReleaseWorkspace(ctx context.Context, workspaceID string) (func(context.Context), error) {
	ids, err := m.queries.ListRunIDs(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to list runs: %w", err)
	}
	for _, id := range ids {
		err = m.queries.DeleteRunEventsOf(ctx, runsdb.DeleteRunEventsOfParams{WorkspaceID: workspaceID, ID: id})
		if err != nil {
			return nil, fmt.Errorf("failed to delete run events: %w", err)
		}
	}

	return func(ctx context.Context) {
		// A file that fails to delete stays behind unreferenced, which only costs storage
		for _, id := range ids {
			if err := m.deps.Storage.DeleteAll(ctx, "runs/"+id); err != nil {
				slog.WarnContext(ctx, "Failed to delete the files of a deleted workspace's run", slog.String("run", id), slog.Any("error", err))
			}
		}
		if err := m.queries.DeletePruneWatermark(ctx, "retention-watermark/"+workspaceID); err != nil {
			slog.WarnContext(ctx, "Failed to delete the retention watermark of a deleted workspace", slog.String("workspace", workspaceID), slog.Any("error", err))
		}
	}, nil
}
