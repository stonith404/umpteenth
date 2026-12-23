//go:build unit

package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/llm"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/providers/providersdb"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

func TestDeletedModelsLeaveTheDefaultModels(t *testing.T) {
	db := testutil.NewDatabaseForTest(t)
	wid := testutil.SeedWorkspace(t, db)
	testutil.Exec(t, db, `INSERT INTO providers (id, workspace_id, name, kind, created_at) VALUES ('p1', $1, 'P', 'openai', $2)`, wid, database.Now())
	for _, id := range []string{"m-kept", "m-gone"} {
		testutil.Exec(t, db, `INSERT INTO models (id, workspace_id, provider_id, model, created_at) VALUES ($1, $2, 'p1', $1, $3)`, id, wid, database.Now())
	}
	testutil.Exec(t, db, `INSERT INTO settings (workspace_id, key, value) VALUES ($1, 'agentModelId', '"m-kept"'), ($1, 'agentEffort', '"high"'), ($1, 'utilityModelId', 'null'), ($1, 'utilityEffort', '"low"'), ($1, 'reflectionModelId', '"m-gone"'), ($1, 'reflectionEffort', '"max"'), ($1, 'defaultImage', '"img"')`, wid)
	jobID := testutil.SeedJob(t, db, wid, "skip")
	testutil.Exec(t, db, `UPDATE jobs SET model_id = 'm-kept', effort = 'high', utility_model_id = 'm-gone', utility_effort = 'max', reflection_effort = 'low' WHERE id = $1`, jobID)

	q := providersdb.New(db)
	require.NoError(t, q.ClearJobEffortsOfModels(context.Background(), providersdb.ClearJobEffortsOfModelsParams{WorkspaceID: wid, ModelID: new("m-gone")}))
	_, err := q.DeleteModel(context.Background(), providersdb.DeleteModelParams{WorkspaceID: wid, ID: "m-gone"})
	require.NoError(t, err)
	require.NoError(t, q.ClearMissingModelSettings(context.Background(), wid))

	// Only the setting that pointed at the deleted model is gone, together with the effort level picked for it, while the utility role's level for the inherited agent model stays
	var keys []string
	rows, err := db.QueryContext(context.Background(), `SELECT key FROM settings WHERE workspace_id = $1 ORDER BY key`, wid)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var k string
		require.NoError(t, rows.Scan(&k))
		keys = append(keys, k)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []string{"agentEffort", "agentModelId", "defaultImage", "utilityEffort"}, keys)

	// The job loses the level it picked for the deleted model, which would otherwise apply to the model it falls back to
	var effort, utilityEffort, reflectionEffort *string
	err = db.QueryRowContext(context.Background(), `SELECT effort, utility_effort, reflection_effort FROM jobs WHERE id = $1`, jobID).Scan(&effort, &utilityEffort, &reflectionEffort)
	require.NoError(t, err)
	assert.Equal(t, "high", *effort)
	assert.Nil(t, utilityEffort)
	assert.Equal(t, "low", *reflectionEffort)
}

func TestRepeatedStatusesFilterModelsOnce(t *testing.T) {
	s, db, wid := newTestService(t)
	testutil.Exec(t, db, `INSERT INTO providers (id, workspace_id, name, kind, created_at) VALUES ('p1', $1, 'P', 'openai', 1)`, wid)
	testutil.Exec(t, db, `INSERT INTO models (id, workspace_id, provider_id, model, enabled, unlisted_at, created_at) VALUES ('on', $1, 'p1', 'on', TRUE, NULL, 1), ('off', $1, 'p1', 'off', FALSE, NULL, 1), ('gone', $1, 'p1', 'gone', TRUE, 1, 1)`, wid)
	m := &Module{service: s, deps: Dependencies{DB: db}}
	ctx := principal.WithPrincipal(t.Context(), principal.Principal{WorkspaceID: wid})

	// One condition per repetition would nest deeper than SQLite allows, and leave Postgres with a large prepared statement for every length
	out, err := m.listModels(ctx, &listModelsInput{Status: strings.Repeat("enabled,disabled,", 2000)})
	require.NoError(t, err)
	var ids []string
	for _, item := range out.Body.Items {
		ids = append(ids, item.ID)
	}
	assert.ElementsMatch(t, []string{"on", "off"}, ids)
}

// allowAllEgress is an egress guard that lets every URL through
type allowAllEgress struct{}

func (allowAllEgress) CheckURL(context.Context, string, string) error { return nil }

func TestBaseURLMustNotCarryCredentials(t *testing.T) {
	m := &Module{deps: Dependencies{Egress: allowAllEgress{}}}
	require.NoError(t, m.checkBaseURL(context.Background(), "https://proxy.example/v1"))
	for _, baseURL := range []string{"https://user:secret@proxy.example/v1", "https://token@proxy.example/v1"} {
		err := m.checkBaseURL(context.Background(), baseURL)
		appErr, ok := apperror.As(err)
		require.True(t, ok, baseURL)
		require.Equal(t, apperror.CodeValidationFailed, appErr.Code(), baseURL)
	}
}

func TestProviderKeyStaysBoundToItsURL(t *testing.T) {
	db := testutil.NewDatabaseForTest(t)
	wid := testutil.SeedWorkspace(t, db)
	q := providersdb.New(db)
	oldURL := "https://original.example/v1"
	require.NoError(t, q.CreateProvider(t.Context(), providersdb.CreateProviderParams{ID: "p", WorkspaceID: wid, Name: "P", Kind: "openai", BaseUrl: &oldURL, ApiKeyEnc: []byte("old-secret")}))
	_, err := q.UpdateProvider(t.Context(), providersdb.UpdateProviderParams{ID: "p", WorkspaceID: wid, Name: "P", BaseUrl: &oldURL})
	require.NoError(t, err)
	row, err := q.GetProvider(t.Context(), providersdb.GetProviderParams{ID: "p", WorkspaceID: wid})
	require.NoError(t, err)
	require.Equal(t, []byte("old-secret"), row.ApiKeyEnc)
	newURL := "https://replacement.example/v1"
	_, err = q.UpdateProvider(t.Context(), providersdb.UpdateProviderParams{ID: "p", WorkspaceID: wid, Name: "P", BaseUrl: &newURL})
	require.NoError(t, err)
	row, err = q.GetProvider(t.Context(), providersdb.GetProviderParams{ID: "p", WorkspaceID: wid})
	require.NoError(t, err)
	require.Empty(t, row.ApiKeyEnc)
	_, err = q.UpdateProvider(t.Context(), providersdb.UpdateProviderParams{ID: "p", WorkspaceID: wid, Name: "P", BaseUrl: &oldURL, ReplaceKey: true, ApiKeyEnc: []byte("replacement-secret")})
	require.NoError(t, err)
	row, err = q.GetProvider(t.Context(), providersdb.GetProviderParams{ID: "p", WorkspaceID: wid})
	require.NoError(t, err)
	require.Equal(t, oldURL, *row.BaseUrl)
	require.Equal(t, []byte("replacement-secret"), row.ApiKeyEnc)
}

// denyAll is a limiter the caller has used up
type denyAll struct{}

func (denyAll) Allow(context.Context, string) (bool, time.Duration, error) {
	return false, time.Minute, nil
}

func TestCallsToProvidersAreRateLimited(t *testing.T) {
	s, db, wid := newTestService(t)
	m := &Module{service: s, deps: Dependencies{DB: db, Egress: allowAllEgress{}, CallLimiter: denyAll{}}}
	ctx := principal.WithPrincipal(t.Context(), principal.Principal{WorkspaceID: wid, UserID: "admin", Role: principal.RoleAdmin})
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	t.Cleanup(srv.Close)
	pid, err := s.CreateProvider(ctx, wid, "Server", llm.KindOpenAI, srv.URL+"/v1", "", "", nil)
	require.NoError(t, err)
	modelID, err := s.CreateModel(ctx, wid, pid, "m", "", llm.Price{}, llm.Caps{})
	require.NoError(t, err)

	// Every request that would call the server is refused before it changes anything
	create := &createProviderInput{}
	create.Body.Name, create.Body.Kind, create.Body.BaseURL = "Second", llm.KindOpenAI, srv.URL+"/v1"
	_, err = m.createProvider(ctx, create)
	assert.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
	_, err = m.syncProvider(ctx, &idInput{ID: pid})
	assert.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
	test := &testProviderInput{ID: pid}
	test.Body.ModelID = modelID
	_, err = m.testProvider(ctx, test)
	assert.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
	update := &updateProviderInput{ID: pid}
	update.Body.APIKey = new("key")
	_, err = m.updateProvider(ctx, update)
	assert.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
	assert.Zero(t, calls.Load())
	rows, err := s.queries.ListAllProviders(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	provider, err := s.queries.GetProvider(ctx, providersdb.GetProviderParams{WorkspaceID: wid, ID: pid})
	require.NoError(t, err)
	assert.Nil(t, provider.ApiKeyEnc)

	// A new name calls nothing
	update.Body.APIKey, update.Body.Name = nil, new("Renamed")
	_, err = m.updateProvider(ctx, update)
	require.NoError(t, err)
}
