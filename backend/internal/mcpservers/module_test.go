//go:build unit

package mcpservers

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/mcpservers/mcpserversdb"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
	"github.com/stonith404/umpteenth/backend/internal/sandbox/fake"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

// denyAll is a limiter the workspace has used up
type denyAll struct{}

func (denyAll) Allow(context.Context, string) (bool, time.Duration, error) {
	return false, 10 * time.Second, nil
}

// countingAdapter counts the sandboxes it is asked to create
type countingAdapter struct {
	*fake.Adapter
	created int
}

func (c *countingAdapter) Create(ctx context.Context, spec sandbox.Spec) (sandbox.Sandbox, error) {
	c.created++
	return c.Adapter.Create(ctx, spec)
}

func TestServerTestsAreRateLimitedBeforeTheyConnect(t *testing.T) {
	m, ctx, _ := newTestModule(t)
	adapter := &countingAdapter{Adapter: fake.New()}
	m.deps.Adapter = adapter
	m.deps.DefaultImage = func(context.Context, string) string { return "img" }
	m.deps.TestLimiter = denyAll{}

	// A caller over the limit starts no test sandbox
	stdio := addServer(t, m, ctx, serverBody{Name: "local", Transport: "stdio", Command: "npx"})
	_, err := m.test(ctx, &idInput{ID: stdio.ID})
	require.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
	require.Zero(t, adapter.created)

	// The answers of an HTTP server take memory on the host, so its test counts as well
	remote := addServer(t, m, ctx, serverBody{Name: "remote", Transport: "http", URL: "http://127.0.0.1:1/mcp"})
	_, err = m.test(ctx, &idInput{ID: remote.ID})
	require.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
}

// blockingAdapter keeps every test sandbox starting until the test ends its context
type blockingAdapter struct {
	*fake.Adapter
	starting chan struct{}
}

func (a *blockingAdapter) Create(ctx context.Context, _ sandbox.Spec) (sandbox.Sandbox, error) {
	a.starting <- struct{}{}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestOnePersonsTestSandboxesAreLimitedOverAllWorkspaces(t *testing.T) {
	m, ctx, _ := newTestModule(t)
	adapter := &blockingAdapter{Adapter: fake.New(), starting: make(chan struct{})}
	m.deps.Adapter = adapter
	m.deps.DefaultImage = func(context.Context, string) string { return "img" }

	// Two tests run in one workspace
	first := addServer(t, m, ctx, serverBody{Name: "local", Transport: "stdio", Command: "npx"})
	blocked, cancel := context.WithCancel(ctx)
	defer cancel()
	for range 2 {
		go func() { _, _ = m.test(blocked, &idInput{ID: first.ID}) }()
		<-adapter.starting
	}

	// A third one is refused in another workspace of the same person too
	other := principal.WithPrincipal(t.Context(), principal.Principal{UserID: "u1", WorkspaceID: testutil.SeedWorkspace(t, m.db)})
	second := addServer(t, m, other, serverBody{Name: "local", Transport: "stdio", Command: "npx"})
	_, err := m.test(other, &idInput{ID: second.ID})
	require.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
}

// repeatedSecrets expands every value to 1000 bytes, unless that passes the limit
type repeatedSecrets struct{}

func (repeatedSecrets) Expand(_ context.Context, _, _ string, limit int) (string, error) {
	if limit < 1000 {
		return "", errors.New("too large")
	}
	return strings.Repeat("x", 1000), nil
}

func TestAllValuesOfAServerShareOneExpansionLimit(t *testing.T) {
	m, ctx, wid := newTestModule(t)
	m.deps.Secrets = repeatedSecrets{}
	env := map[string]string{}
	for i := range maxExpandedBytes / 1000 {
		env[strconv.Itoa(i)] = "{{secret:w}}"
	}
	_, err := m.expandAll(ctx, wid, env)
	require.NoError(t, err)
	env["one more"] = "{{secret:w}}"
	_, err = m.expandAll(ctx, wid, env)
	require.ErrorContains(t, err, "too large")
}

func TestOversizedToolListsAreNotCached(t *testing.T) {
	m, ctx, _ := newTestModule(t)
	server := addServer(t, m, ctx, serverBody{Name: "growing", Transport: "http", URL: "http://127.0.0.1:1/mcp"})
	for _, tc := range []struct {
		description int
		cached      bool
	}{
		{description: 1000, cached: true},
		{description: maxToolsCacheBytes},
	} {
		testutil.Exec(t, m.db, "UPDATE mcp_servers SET url = $1 WHERE id = $2", newDescribedServer(t, "t", strings.Repeat("x", tc.description)).URL+"/mcp", server.ID)
		out, err := m.test(ctx, &idInput{ID: server.ID})
		require.NoError(t, err)
		require.True(t, out.Body.OK, out.Body.Error)
		require.Len(t, out.Body.Tools, 1)
		got, err := m.get(ctx, &idInput{ID: server.ID})
		require.NoError(t, err)
		require.Equal(t, tc.cached, got.Body.ToolsCachedAt != nil)
	}
}

func TestOversizedServerSettingsAreRefused(t *testing.T) {
	m, ctx, _ := newTestModule(t)
	server := addServer(t, m, ctx, serverBody{Name: "local", Transport: "stdio", Command: "npx", Env: map[string]string{"A": strings.Repeat("x", maxConfigBytes/2)}})

	// Every "<" is stored as six bytes, which count instead of the one in the request
	_, err := m.update(ctx, &updateInput{ID: server.ID, Body: serverBody{Name: "local", Transport: "stdio", Command: "npx", Env: map[string]string{"A": strings.Repeat("<", maxConfigBytes/2)}}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
}

func TestStaleServerUpdateCannotRebindANewLogin(t *testing.T) {
	m, ctx, wid := newTestModule(t)
	server := addServer(t, m, ctx, serverBody{Name: "original", Transport: "http", URL: "http://127.0.0.1:1/mcp"})
	before, err := m.queries.GetServer(ctx, mcpserversdb.GetServerParams{WorkspaceID: wid, ID: server.ID})
	require.NoError(t, err)

	// Another request moves the server and finishes its login before the stale update writes
	testutil.Exec(t, m.db, "UPDATE mcp_servers SET url = $1, oauth_credentials = $2, oauth_logged_in_at = $3 WHERE id = $4", "https://replacement.example/mcp", "replacement-login", 2, server.ID)
	n, err := m.queries.UpdateServer(ctx, mcpserversdb.UpdateServerParams{
		WorkspaceID: wid, ID: server.ID, Name: "stale", Transport: before.Transport, Url: before.Url,
		Args: before.Args, Env: before.Env, Headers: before.Headers, OauthConfig: before.OauthConfig, Enabled: before.Enabled,
		PreviousTransport: before.Transport, PreviousUrl: new(deref(before.Url)), PreviousOauthConfig: before.OauthConfig,
	})
	require.NoError(t, err)
	require.Zero(t, n)
	after, err := m.queries.GetServer(ctx, mcpserversdb.GetServerParams{WorkspaceID: wid, ID: server.ID})
	require.NoError(t, err)
	require.Equal(t, "https://replacement.example/mcp", deref(after.Url))
	require.Equal(t, "replacement-login", string(after.OauthCredentials))
}
