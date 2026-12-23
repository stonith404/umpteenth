package mcp

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"sync"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/stonith404/umpteenth/backend/internal/egress"
)

// Limits of one message from an MCP server, on every transport
const (
	// maxMessageBytes leaves room for a screenshot or a file as base64
	maxMessageBytes = 4 << 20
	// maxMessageValues bounds the JSON values of a message, since the SDK decodes each into a map or struct many times its size
	maxMessageValues = 100_000
	// maxPendingReplies bounds the requests of a server it hasn't taken the reply to, since the SDK keeps each one in memory until then
	// Honest servers only send a ping or ask for the roots now and then
	maxPendingReplies = 16
)

var errTooManyRequests = errors.New("the server sends requests without taking the replies")

// toolCall marks the context of a tool call, which tells its HTTP request from the reply to a request of the server
type toolCall struct{}

// sessionTransport applies the message limits to the responses of an HTTP server, and ends its requests with the session or once too many replies are pending
type sessionTransport struct {
	base    http.RoundTripper
	session context.Context
	abort   func()
	pending atomic.Int64
}

func (t *sessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// The request also covers reading the response, so it is only released with the body
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(t.session, cancel)

	// Tool calls may take long and run in parallel, while everything else but a few requests of the SDK are replies
	reply := req.Context().Value(toolCall{}) == nil
	release := sync.OnceFunc(func() {
		stop()
		cancel()
		if reply {
			t.pending.Add(-1)
		}
	})
	if reply && t.pending.Add(1) > maxPendingReplies {
		release()
		t.abort()
		return nil, errTooManyRequests
	}

	// The session cancels its requests in the background, so one that starts after its end could still reach the server
	// Only a check after counting the request is safe, since the end of the session is what makes room for more replies
	if err := t.session.Err(); err != nil {
		release()
		return nil, err
	}
	resp, err := t.base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		release()
		return nil, err
	}
	resp.Body = &releasingBody{ReadCloser: resp.Body, release: release}

	// The SDK reads every successful GET as an event stream whatever its content type says, while even event streams with an error status are read in full
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	events := resp.StatusCode >= 200 && resp.StatusCode < 300 && (req.Method == http.MethodGet || mediaType == "text/event-stream")

	// Event streams are long-lived, so the SDK limits the bytes of each event instead
	if !events {
		resp.Body = http.MaxBytesReader(nil, resp.Body, maxMessageBytes)
	}
	resp.Body = egress.LimitValues(resp.Body, maxMessageValues, events)
	return resp, nil
}

type releasingBody struct {
	io.ReadCloser
	release func()
}

func (b *releasingBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}

// boundedStdio ends the session of a stdio server once too many replies are pending
type boundedStdio struct{ sdk.IOTransport }

func (t *boundedStdio) Connect(ctx context.Context) (sdk.Connection, error) {
	conn, err := t.IOTransport.Connect(ctx)
	return &boundedConnection{Connection: conn}, err
}

type boundedConnection struct {
	sdk.Connection
	pending atomic.Int64
}

func (c *boundedConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	msg, err := c.Connection.Read(ctx)
	if req, ok := msg.(*jsonrpc.Request); ok && req.IsCall() && c.pending.Add(1) > maxPendingReplies {
		return nil, errTooManyRequests
	}
	return msg, err
}

func (c *boundedConnection) Write(ctx context.Context, msg jsonrpc.Message) error {
	if _, ok := msg.(*jsonrpc.Response); ok {
		defer c.pending.Add(-1)
	}
	return c.Connection.Write(ctx, msg)
}

// requestURL matches how net/http names the request in front of an error, which the SDK often only passes on as text
var requestURL = regexp.MustCompile(`(?:parse|Get|Post|Delete) "(?:[^"\\]|\\.)*": `)

// withoutURL leaves request URLs out of an error's text, since they can carry an API key and sandboxes get to read the errors of MCP servers
type withoutURL struct{ error }

func (e withoutURL) Error() string { return requestURL.ReplaceAllString(e.error.Error(), "") }
func (e withoutURL) Unwrap() error { return e.error }
