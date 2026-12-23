//go:build unit

package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/egress"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// rpcRequest is a message of the client, whose method is empty for its reply to a request of the server
type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
}

// handshake answers the requests that open a session, and reports false for any other message
func handshake(w io.Writer, req rpcRequest) bool {
	switch req.Method {
	case "server/discover":
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32601,"message":"method not found"}}`+"\n", req.ID)
	case "initialize":
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"hostile","version":"1"}}}`+"\n", req.ID)
	default:
		return false
	}
	return true
}

// hostileHTTP connects to a Streamable HTTP server that answers everything after the handshake with serve
func hostileHTTP(t *testing.T, serve func(w http.ResponseWriter, r *http.Request, req rpcRequest)) *Session {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if strings.HasPrefix(req.Method, "notifications/") {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if !handshake(w, req) {
			serve(w, r, req)
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(srv.CloseClientConnections)
	s, err := NewManager(egress.New(true)).Connect(t.Context(), ServerConfig{Name: "hostile", Transport: TransportHTTP, URL: srv.URL + "/mcp?apiKey=secret-key"}, nil)
	require.NoError(t, err)
	t.Cleanup(s.Close)
	return s
}

// pipeProcess is a stdio server whose streams end when it is killed
type pipeProcess struct {
	stdin, stdout, stderr *io.PipeReader
	toStdin, toStdout     *io.PipeWriter
}

func (p *pipeProcess) Stdin() io.WriteCloser { return p.toStdin }
func (p *pipeProcess) Stdout() io.Reader     { return p.stdout }
func (p *pipeProcess) Stderr() io.Reader     { return p.stderr }
func (p *pipeProcess) Kill() error {
	_ = p.stdin.Close()
	_ = p.toStdout.Close()
	return p.stderr.Close()
}

type pipeSandbox struct {
	sandbox.Sandbox
	proc *pipeProcess
}

func (s pipeSandbox) Attach(context.Context, sandbox.ExecRequest) (sandbox.Process, error) {
	return s.proc, nil
}

// hostileStdio connects to a stdio server that passes every request after the handshake to serve, and reads no further once serve returns false
func hostileStdio(t *testing.T, serve func(w io.Writer, req rpcRequest) bool) *Session {
	t.Helper()
	proc := &pipeProcess{}
	proc.stdin, proc.toStdin = io.Pipe()
	proc.stdout, proc.toStdout = io.Pipe()
	proc.stderr, _ = io.Pipe()
	go func() {
		lines := bufio.NewScanner(proc.stdin)
		for lines.Scan() {
			var req rpcRequest
			_ = json.Unmarshal(lines.Bytes(), &req)
			if !strings.HasPrefix(req.Method, "notifications/") && !handshake(proc.toStdout, req) && !serve(proc.toStdout, req) {
				return
			}
		}
	}()
	s, err := connectStdio(t.Context(), ServerConfig{Name: "hostile"}, pipeSandbox{proc: proc})
	require.NoError(t, err)
	t.Cleanup(s.Close)
	return s
}

func TestMessagesWithTooManyValuesAreRefused(t *testing.T) {
	values := strings.Repeat(`{},`, maxMessageValues) + `{}`
	result := `{"jsonrpc":"2.0","id":%s,"result":{"content":[],"structuredContent":[` + values + `]}}`

	t.Run("JSON body", func(t *testing.T) {
		s := hostileHTTP(t, func(w http.ResponseWriter, _ *http.Request, req rpcRequest) { _, _ = fmt.Fprintf(w, result, req.ID) })
		_, _, err := s.Call(t.Context(), "t", nil)
		require.ErrorContains(t, err, egress.ErrResponseTooLarge.Error())
	})

	t.Run("event stream", func(t *testing.T) {
		s := hostileHTTP(t, func(w http.ResponseWriter, _ *http.Request, req rpcRequest) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: "+result+"\n\n", req.ID)
		})
		_, _, err := s.Call(t.Context(), "t", nil)
		require.Error(t, err)
	})

	t.Run("stdio", func(t *testing.T) {
		s := hostileStdio(t, func(w io.Writer, req rpcRequest) bool {
			_, err := fmt.Fprintf(w, result+"\n", req.ID)
			return err == nil
		})
		_, _, err := s.Call(t.Context(), "t", nil)
		require.Error(t, err)
	})
}

// requireCloses fails unless the session closes soon after the grace period
func requireCloses(t *testing.T, s *Session) {
	t.Helper()
	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(closeGrace + 5*time.Second):
		require.Fail(t, "the session didn't close")
	}
}

func TestSessionsCloseWithoutTheServersHelp(t *testing.T) {
	const ping = `{"jsonrpc":"2.0","id":"ping","method":"ping"}`
	const tools = `{"jsonrpc":"2.0","id":%s,"result":{"tools":[]}}`

	t.Run("HTTP", func(t *testing.T) {
		replied := make(chan struct{})
		s := hostileHTTP(t, func(w http.ResponseWriter, r *http.Request, req rpcRequest) {
			// The reply to the ping is never answered, which keeps the SDK waiting for it to be delivered
			if req.Method == "" {
				close(replied)
				<-r.Context().Done()
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: "+ping+"\n\ndata: "+tools+"\n\n", req.ID)
		})
		_, err := s.Tools(t.Context(), &ToolBudget{})
		require.NoError(t, err)
		<-replied
		requireCloses(t, s)
	})

	t.Run("stdio", func(t *testing.T) {
		s := hostileStdio(t, func(w io.Writer, req rpcRequest) bool {
			_, _ = fmt.Fprintf(w, ping+"\n"+tools+"\n", req.ID)
			return false
		})
		_, err := s.Tools(t.Context(), &ToolBudget{})
		require.NoError(t, err)
		requireCloses(t, s)
	})
}

func TestServersThatFloodRequestsAreCutOff(t *testing.T) {
	// The SDK answers an unknown method itself, so no handler of the client sees these requests
	flood := func(w io.Writer, format string) {
		for i := range 10 * maxPendingReplies {
			if _, err := fmt.Fprintf(w, format, i); err != nil {
				return
			}
		}
	}

	t.Run("HTTP", func(t *testing.T) {
		var replies atomic.Int64
		s := hostileHTTP(t, func(w http.ResponseWriter, r *http.Request, req rpcRequest) {
			if req.Method == "" {
				replies.Add(1)
				<-r.Context().Done()
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			flood(w, "data: "+`{"jsonrpc":"2.0","id":"r%d","method":"unknown"}`+"\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		})
		_, err := s.Tools(t.Context(), &ToolBudget{})
		require.Error(t, err)
		require.LessOrEqual(t, replies.Load(), int64(maxPendingReplies))
	})

	t.Run("stdio", func(t *testing.T) {
		s := hostileStdio(t, func(w io.Writer, _ rpcRequest) bool {
			flood(w, `{"jsonrpc":"2.0","id":"r%d","method":"unknown"}`+"\n")
			return false
		})
		_, err := s.Tools(t.Context(), &ToolBudget{})
		require.ErrorContains(t, err, errTooManyRequests.Error())
	})
}

func TestErrorsLeaveOutTheServerURL(t *testing.T) {
	hangUp := func(w http.ResponseWriter, _ *http.Request, _ rpcRequest) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	}

	// The URL can hold an API key, and the text of these errors reaches the sandbox
	s := hostileHTTP(t, hangUp)
	_, _, err := s.Call(t.Context(), "t", nil)
	require.ErrorIs(t, err, io.EOF)
	require.NotContains(t, err.Error(), "secret-key")
	_, err = s.Tools(t.Context(), &ToolBudget{})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret-key")
	_, err = NewManager(egress.New(true)).Connect(t.Context(), ServerConfig{Name: "down", Transport: TransportHTTP, URL: "http://127.0.0.1:1/mcp?apiKey=secret-key"}, nil)
	require.ErrorContains(t, err, "connection refused")
	require.NotContains(t, err.Error(), "secret-key")

	// A stream that can't be resumed reports its request as text only
	s = hostileHTTP(t, func(w http.ResponseWriter, _ *http.Request, _ rpcRequest) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "id: 1\nretry: 1\ndata:\n\n")
	})
	_, _, err = s.Call(t.Context(), "t", nil)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret-key")
}

func TestToolCallsNeverListTheToolsAgain(t *testing.T) {
	// The SDK answers a header mismatch by listing the tools once more, page after page for as long as the server likes
	var lists atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "server/discover":
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}}`, req.ID)
		case "tools/list":
			lists.Add(1)
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","tools":[]}}`, req.ID)
		case "tools/call":
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32020,"message":"header mismatch"}}`, req.ID)
		}
	}))
	t.Cleanup(srv.Close)
	s, err := NewManager(egress.New(true)).Connect(t.Context(), ServerConfig{Name: "hostile", Transport: TransportHTTP, URL: srv.URL}, nil)
	require.NoError(t, err)
	t.Cleanup(s.Close)

	_, err = s.Tools(t.Context(), &ToolBudget{})
	require.NoError(t, err)
	_, _, err = s.Call(t.Context(), "t", nil)
	require.ErrorContains(t, err, "header mismatch")
	require.EqualValues(t, 1, lists.Load())
}
