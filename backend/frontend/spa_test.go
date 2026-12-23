//go:build unit

package frontend

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// slowClient records what bounds the memory and time of a response whose client reads slowly
type slowClient struct {
	*httptest.ResponseRecorder
	deadline     time.Time
	largestWrite int
}

func (c *slowClient) SetWriteDeadline(deadline time.Time) error {
	c.deadline = deadline
	return nil
}

func (c *slowClient) Write(p []byte) (int, error) {
	c.largestWrite = max(c.largestWrite, len(p))
	return c.ResponseRecorder.Write(p)
}

func TestAssetsAreSentInPiecesAndWithADeadline(t *testing.T) {
	plain, compressed := bytes.Repeat([]byte("a"), 1<<20), bytes.Repeat([]byte("b"), 1<<19)
	h, err := spaHandler(fstest.MapFS{
		"index.html":               {Data: []byte("<html>")},
		"_app/immutable/app.js":    {Data: plain},
		"_app/immutable/app.js.br": {Data: compressed},
	})
	require.NoError(t, err)

	for encoding, want := range map[string][]byte{"": plain, "br": compressed} {
		req := httptest.NewRequest(http.MethodGet, "/_app/immutable/app.js", nil)
		req.Header.Set("Accept-Encoding", encoding)
		w := &slowClient{ResponseRecorder: httptest.NewRecorder()}
		h.ServeHTTP(w, req)

		assert.Equal(t, encoding, w.Header().Get("Content-Encoding"))
		assert.True(t, bytes.Equal(want, w.Body.Bytes()))
		assert.LessOrEqual(t, w.largestWrite, 64<<10)
		assert.WithinDuration(t, time.Now().Add(time.Minute), w.deadline, 10*time.Second)
	}
}
