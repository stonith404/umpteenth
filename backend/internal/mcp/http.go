package mcp

import (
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

// responseLimitTransport applies the message limits to the responses of an HTTP server
type responseLimitTransport struct {
	base http.RoundTripper
}

func (t *responseLimitTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}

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
