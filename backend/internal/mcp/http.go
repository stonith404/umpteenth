package mcp

import (
	"context"
	"io"
	"mime"
	"net/http"

	"github.com/stonith404/umpteenth/backend/internal/egress"
)

// Limits of one message from an MCP server, on every transport
const (
	// maxMessageBytes leaves room for a screenshot or a file as base64
	maxMessageBytes = 4 << 20
	// maxMessageValues bounds the JSON values of a message, since the SDK decodes each into a map or struct many times its size
	maxMessageValues = 100_000
)

// sessionTransport applies the message limits to the responses of an HTTP server, and ends its requests with the session
type sessionTransport struct {
	base    http.RoundTripper
	session context.Context
}

func (t *sessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// The request also covers reading the response, so it is only released with the body
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(t.session, cancel)
	release := func() { stop(); cancel() }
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
