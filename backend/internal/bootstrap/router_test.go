//go:build unit

package bootstrap

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConnectionsThatNeverSendTheirBodyAreClosed(t *testing.T) {
	// No route reads the body here, like the frontend, which answers every path the API doesn't have
	srv := httptest.NewServer(limitBodyRead(http.NotFoundHandler(), 100*time.Millisecond))
	t.Cleanup(srv.Close)

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = conn.Write([]byte("POST /login HTTP/1.1\r\nHost: umpteenth.example.com\r\nContent-Length: 10\r\n\r\n"))
	require.NoError(t, err)

	// Reading up to the end only succeeds once the server closed the connection
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, err = io.ReadAll(conn)
	require.NoError(t, err)
}
