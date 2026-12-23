//go:build unit

package jobs

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/httpserver"
	"github.com/stonith404/umpteenth/backend/internal/jobs/jobsdb"
	"github.com/stonith404/umpteenth/backend/internal/playbook"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/runner"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

func newStateStoreForTest(t *testing.T, db *database.DB) *StateStore {
	jobID := testutil.SeedJob(t, db, testutil.SeedWorkspace(t, db), ConcurrencySkip)
	return &StateStore{db: db, queries: jobsdb.New(db), locks: &stateLocks{}, jobID: jobID}
}

// databaseForConcurrentWrites returns a database that makes concurrent transactions wait like in production
// An in-memory SQLite database fails fast on locks instead, so SQLite runs on a file
func databaseForConcurrentWrites(t *testing.T) *database.DB {
	db := testutil.NewDatabaseForTest(t)
	if db.Engine() != database.EngineSQLite {
		return db
	}
	db, err := database.Open(t.Context(), database.EngineSQLite, filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, database.Migrate(t.Context(), db))
	return db
}

// fillState writes keys straight into the table, a fast way to bring a job's state close to its limits
func fillState(t *testing.T, db *database.DB, jobID, prefix string, n int, value string) {
	ctx := context.Background()
	err := db.InTx(ctx, func(tx *database.Tx) error {
		for i := range n {
			_, err := tx.ExecContext(ctx, "INSERT INTO job_state (job_id, key, value, updated_at) VALUES ($1, $2, $3, 0)", jobID, fmt.Sprintf("%s%03d", prefix, i), value)
			if err != nil {
				return err
			}
		}
		return nil
	})
	require.NoError(t, err)
}

func TestStateStopsAcceptingNewKeysAtTheLimit(t *testing.T) {
	db := testutil.NewDatabaseForTest(t)
	store := newStateStoreForTest(t, db)
	ctx := context.Background()
	fillState(t, db, store.jobID, "k", runner.MaxStateKeys, "v")

	// A new key is refused, while an existing key can still be updated
	err := store.Set(ctx, "one-too-many", "v")
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
	require.NoError(t, store.Set(ctx, "k007", "updated"))
}

func TestStateStopsGrowingAtTheSizeLimit(t *testing.T) {
	store := newStateStoreForTest(t, testutil.NewDatabaseForTest(t))
	ctx := context.Background()
	mib := strings.Repeat("<", 1<<20)

	// Fifteen values of 1 MiB fit, and a sixteenth would take keys and values past 16 MiB
	for i := range 15 {
		require.NoError(t, store.Set(ctx, fmt.Sprintf("k%02d", i), mib))
	}
	err := store.Set(ctx, "k15", mib)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
	assert.Contains(t, err.Error(), "may total at most 16 MiB")

	// Sizes count in bytes, so multi-byte characters can't slip past the limit
	err = store.Set(ctx, "k15", strings.Repeat("ü", 1<<19))
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)

	// Replacing a value only counts its growth, so shrinking one key makes room for another
	require.NoError(t, store.Set(ctx, "k00", mib))
	require.NoError(t, store.Set(ctx, "k00", "small"))
	require.NoError(t, store.Set(ctx, "k15", mib))

	// Listing returns the whole state, which stays within the limit
	all, err := store.List(ctx)
	require.NoError(t, err)
	assert.Len(t, all, 16)
}

func TestStateLimitsHoldForConcurrentWrites(t *testing.T) {
	ctx := context.Background()

	// setAll writes every key at once and returns how many writes got through, failing on anything but a refusal
	// Each write comes from a replica of its own, so only the database keeps them apart
	setAll := func(store *StateStore, keys []string, value string) int {
		var (
			mu       sync.Mutex
			accepted int
			wg       sync.WaitGroup
		)
		for _, key := range keys {
			replica := *store
			replica.locks = &stateLocks{}
			wg.Go(func() {
				err := replica.Set(ctx, key, value)
				if err != nil {
					assert.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
					return
				}
				mu.Lock()
				accepted++
				mu.Unlock()
			})
		}
		wg.Wait()
		return accepted
	}
	keys := func(prefix string, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%s%03d", prefix, i)
		}
		return out
	}

	// New keys racing for the last free places don't take the state past its key limit
	db := databaseForConcurrentWrites(t)
	store := newStateStoreForTest(t, db)
	fillState(t, db, store.jobID, "k", runner.MaxStateKeys-10, "v")
	assert.Equal(t, 10, setAll(store, keys("race", 50), "v"))
	usage, err := store.queries.StateUsage(ctx, store.jobID)
	require.NoError(t, err)
	assert.EqualValues(t, runner.MaxStateKeys, usage.Keys)

	// Large values racing for the last free megabytes don't take it past its size limit
	store = newStateStoreForTest(t, db)
	fillState(t, db, store.jobID, "k", 14, strings.Repeat("a", 1<<20))
	assert.Equal(t, 1, setAll(store, keys("race", 8), strings.Repeat("a", 1<<20)))
	usage, err = store.queries.StateUsage(ctx, store.jobID)
	require.NoError(t, err)
	assert.LessOrEqual(t, usage.Bytes, int64(runner.MaxStateBytes))
}

func TestStateWritesOfAJobTakeTurnsOnAReplica(t *testing.T) {
	ctx := context.Background()
	var locks stateLocks

	// A second writer of the same job waits, while a writer of another job goes ahead
	unlock, err := locks.lock(ctx, "a")
	require.NoError(t, err)
	other, err := locks.lock(ctx, "b")
	require.NoError(t, err)
	other()
	waiting, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	_, err = locks.lock(waiting, "a")
	require.ErrorIs(t, err, context.DeadlineExceeded)

	// The next writer gets its turn once the first one is done, and the job's entry goes away with its last writer
	unlock()
	unlock, err = locks.lock(ctx, "a")
	require.NoError(t, err)
	unlock()
	assert.Empty(t, locks.jobs)

	// A write waits for its turn before it touches the database, so writers queued behind another hold no connection
	store := newStateStoreForTest(t, testutil.NewDatabaseForTest(t))
	unlock, err = store.locks.lock(ctx, store.jobID)
	require.NoError(t, err)
	waiting, cancel = context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, store.Set(waiting, "k", "v"), context.DeadlineExceeded)
	unlock()
	_, found, err := store.Get(ctx, "k")
	require.NoError(t, err)
	assert.False(t, found)
}

func TestStateWritesWithABaseRefuseChangedEntries(t *testing.T) {
	store := newStateStoreForTest(t, testutil.NewDatabaseForTest(t))
	ctx := context.Background()
	isConflict := func(err error) bool { return apperror.IsCode(err, apperror.CodeConflict) }
	updatedAt := func(key string) int64 {
		row, err := store.queries.GetState(ctx, jobsdb.GetStateParams{JobID: store.jobID, Key: key})
		require.NoError(t, err)
		return row.UpdatedAt
	}
	none := int64(0)

	// A base of 0 only adds a key, so a key a run wrote meanwhile is kept
	require.NoError(t, store.set(ctx, "seen", "first", &none))
	require.True(t, isConflict(store.set(ctx, "seen", "second", &none)))

	// An edit saves while the entry is the one it started from, and is refused once someone else wrote it
	seen := updatedAt("seen")
	testutil.Exec(t, store.db, "UPDATE job_state SET value = 'by a run', updated_at = $1 WHERE job_id = $2 AND key = 'seen'", seen+1, store.jobID)
	require.True(t, isConflict(store.set(ctx, "seen", "stale edit", &seen)))
	current := updatedAt("seen")
	require.NoError(t, store.set(ctx, "seen", "fresh edit", &current))

	// An edit of an entry deleted meanwhile doesn't bring it back
	testutil.Exec(t, store.db, "DELETE FROM job_state WHERE job_id = $1 AND key = 'seen'", store.jobID)
	current++
	require.True(t, isConflict(store.set(ctx, "seen", "late edit", &current)))
	_, found, err := store.Get(ctx, "seen")
	require.NoError(t, err)
	require.False(t, found)
}

func TestStateSearchReadsOnlyTheStartOfAValue(t *testing.T) {
	m, _, db := newTestModule(t)
	wid := testutil.SeedWorkspace(t, db)
	jobID := testutil.SeedJob(t, db, wid, ConcurrencySkip)
	fillState(t, db, jobID, "k", 1, "Start"+strings.Repeat("ü", 2000)+"End")
	ctx := principal.WithPrincipal(t.Context(), principal.Principal{WorkspaceID: wid})

	for term, want := range map[string]int{"start": 1, "k000": 1, "end": 0} {
		out, err := m.listState(ctx, &listStateInput{ID: jobID, ListParams: httpserver.ListParams{Search: term}})
		require.NoError(t, err)
		assert.Len(t, out.Body.Items, want, term)
	}
}

func TestOnlyPeopleSaveNoStateWithoutStorage(t *testing.T) {
	m, queue, db := newTestModule(t)
	wid := testutil.SeedWorkspace(t, db)
	jobID := testutil.SeedJob(t, db, wid, ConcurrencySkip)
	ctx := principal.WithPrincipal(t.Context(), principal.Principal{WorkspaceID: wid})
	queue.refuse = apperror.Conflict("out of storage")

	_, err := m.putState(ctx, &putStateInput{ID: jobID, Key: "note"})
	assert.True(t, apperror.IsCode(err, apperror.CodeConflict), err)

	// A run that lost the place it got to would do its work again the next time, so it still saves its state
	require.NoError(t, m.ForJob(jobID).Set(ctx, "cursor", "5"))
}

func TestDeletingAJobDeletesItsStateAndPlaybookForGood(t *testing.T) {
	m, _, db := newTestModule(t)
	wid := testutil.SeedWorkspace(t, db)
	jobID := testutil.SeedJob(t, db, wid, ConcurrencySkip)
	ctx := principal.WithPrincipal(t.Context(), principal.Principal{WorkspaceID: wid})
	save := func() error {
		_, err := m.deps.Playbooks.Save(ctx, wid, jobID, playbook.Content{}, playbook.VersionMeta{Author: playbook.AuthorReflection})
		return err
	}
	store := m.ForJob(jobID)
	require.NoError(t, store.Set(ctx, "cursor", "5"))
	require.NoError(t, save())
	_, err := m.archive(ctx, &idInput{ID: jobID})
	require.NoError(t, err)

	// A run or reflection that outlives the job can't store anything anymore, and learns that the state is gone rather than empty
	assert.True(t, apperror.IsCode(store.Set(ctx, "cursor", "6"), apperror.CodeNotFound))
	assert.True(t, apperror.IsCode(save(), apperror.CodeNotFound))
	_, _, err = store.Get(ctx, "cursor")
	assert.True(t, apperror.IsCode(err, apperror.CodeNotFound), err)
	_, err = store.List(ctx)
	assert.True(t, apperror.IsCode(err, apperror.CodeNotFound), err)

	var left int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM job_state) + (SELECT COUNT(*) FROM playbook_versions)").Scan(&left))
	assert.Zero(t, left)
}
