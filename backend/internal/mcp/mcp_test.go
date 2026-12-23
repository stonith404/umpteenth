//go:build unit

package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/egress"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// hostileSession connects to an in-memory server whose tools/list answers come from list instead of its registry
func hostileSession(t *testing.T, list func(cursor string) *sdk.ListToolsResult) *Session {
	t.Helper()
	server := sdk.NewServer(&sdk.Implementation{Name: "hostile", Version: "1"}, nil)
	server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if method == "tools/list" {
				return list(req.GetParams().(*sdk.ListToolsParams).Cursor), nil
			}
			return next(ctx, method, req)
		}
	})
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return &Session{cfg: ServerConfig{Name: "hostile"}, cs: cs, abort: func() {}}
}

func TestDuplicateToolNamesAreListedOnce(t *testing.T) {
	tool := &sdk.Tool{Name: "search", InputSchema: map[string]any{"type": "object"}}
	s := hostileSession(t, func(cursor string) *sdk.ListToolsResult {
		if cursor == "" {
			return &sdk.ListToolsResult{Tools: []*sdk.Tool{tool, tool}, NextCursor: "2"}
		}
		return &sdk.ListToolsResult{Tools: []*sdk.Tool{tool}}
	})
	tools, err := s.Tools(t.Context(), &ToolBudget{})
	require.NoError(t, err)
	require.Len(t, tools, 1)
}

func TestToolsWithOverlongNamesAreLeftOut(t *testing.T) {
	schema := map[string]any{"type": "object"}
	longest := strings.Repeat("n", 128)
	s := hostileSession(t, func(string) *sdk.ListToolsResult {
		return &sdk.ListToolsResult{Tools: []*sdk.Tool{{Name: longest + "n", InputSchema: schema}, {Name: longest, InputSchema: schema}}}
	})
	tools, err := s.Tools(t.Context(), &ToolBudget{})
	require.NoError(t, err)
	require.Len(t, tools, 1)
	require.Equal(t, longest, tools[0].Name)
}

func TestEndlessToolPagesStop(t *testing.T) {
	s := hostileSession(t, func(string) *sdk.ListToolsResult {
		return &sdk.ListToolsResult{Tools: []*sdk.Tool{}, NextCursor: "again"}
	})
	_, err := s.Tools(t.Context(), &ToolBudget{})
	require.ErrorContains(t, err, "more pages")
}

func TestToolCatalogCountIsBoundedAcrossPages(t *testing.T) {
	s := hostileSession(t, func(cursor string) *sdk.ListToolsResult {
		page := 0
		if cursor != "" {
			_, _ = fmt.Sscanf(cursor, "%d", &page)
		}
		tools := make([]*sdk.Tool, 0, 100)
		for i := range 100 {
			tools = append(tools, &sdk.Tool{Name: fmt.Sprintf("tool-%d", page*100+i), InputSchema: map[string]any{"type": "object"}})
		}
		next := ""
		if page < 5 {
			next = fmt.Sprint(page + 1)
		}
		return &sdk.ListToolsResult{Tools: tools, NextCursor: next}
	})

	_, err := s.Tools(t.Context(), &ToolBudget{})
	require.ErrorContains(t, err, "at most 512 MCP tools")
}

func TestToolCatalogBytesAreBounded(t *testing.T) {
	s := hostileSession(t, func(string) *sdk.ListToolsResult {
		return &sdk.ListToolsResult{Tools: []*sdk.Tool{{Name: "oversized", Description: strings.Repeat("x", maxToolBytes), InputSchema: map[string]any{"type": "object"}}}}
	})

	_, err := s.Tools(t.Context(), &ToolBudget{})
	require.ErrorContains(t, err, "may total at most")
}

func TestToolPagesCountEvenIfTheirToolsAreLeftOut(t *testing.T) {
	// The SDK keeps every page for as long as the session lasts, whether its tools are used or not
	tool := &sdk.Tool{Name: "same", Description: strings.Repeat("x", maxToolBytes/10), InputSchema: map[string]any{"type": "object"}}
	page := 0
	s := hostileSession(t, func(string) *sdk.ListToolsResult {
		page++
		return &sdk.ListToolsResult{Tools: []*sdk.Tool{tool}, NextCursor: fmt.Sprint(page)}
	})
	_, err := s.Tools(t.Context(), &ToolBudget{})
	require.ErrorContains(t, err, "may total at most")
	require.Equal(t, 10, page)
}

func TestToolNamesCannotCollideAfterSanitizingOrTruncating(t *testing.T) {
	pairs := [][2]string{
		{"a", "b/c"},
		{"a", "b?c"},
		{"a", "b__c"},
		{"a__b", "c"},
		{strings.Repeat("a", 64), "first"},
		{strings.Repeat("a", 64), "second"},
	}
	seen := map[string]bool{}
	for _, pair := range pairs {
		name := ToolName(pair[0], pair[1])
		require.LessOrEqual(t, len(name), 64)
		require.Regexp(t, `^[A-Za-z0-9_-]+$`, name)
		require.False(t, seen[name], "duplicate provider name %q", name)
		seen[name] = true
		require.Equal(t, name, ToolName(pair[0], pair[1]))
	}
}

func TestHeadersStayWithTheServerOrigin(t *testing.T) {
	var mu sync.Mutex
	var elsewhereKeys []string
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		elsewhereKeys = append(elsewhereKeys, r.Header.Get("X-Api-Key"))
		mu.Unlock()
		http.NotFound(w, r)
	}))
	t.Cleanup(elsewhere.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "event: endpoint\ndata: %s/messages\n\n", elsewhere.URL)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)

	// The legacy SSE stream sends messages to another origin, but the configured credentials stay behind
	m := NewManager(egress.New(true))
	_, err := m.Connect(t.Context(), ServerConfig{Name: "r", Transport: TransportHTTP, URL: srv.URL + "/mcp", Headers: map[string]string{"X-Api-Key": "key"}}, nil)
	require.Error(t, err)
	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, elsewhereKeys)
	for _, key := range elsewhereKeys {
		require.Empty(t, key)
	}
}

// recordingSandbox keeps the request of the process a test starts, and refuses to start it
type recordingSandbox struct {
	sandbox.Sandbox
	req sandbox.ExecRequest
}

func (s *recordingSandbox) Attach(_ context.Context, req sandbox.ExecRequest) (sandbox.Process, error) {
	s.req = req
	return nil, errors.New("not started")
}

func TestStdioServersStartWhereTheAgentCannotWrite(t *testing.T) {
	sb := &recordingSandbox{}
	_, err := connectStdio(t.Context(), ServerConfig{Name: "github", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-github"}}, sb)
	require.Error(t, err)

	// The agent can write /tmp and /workspace, where a planted node_modules or Python module would run instead of the server
	assert.Equal(t, "/", sb.req.WorkDir)
	assert.Equal(t, sandbox.UserMCP, sb.req.User)
}
