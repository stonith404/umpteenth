//go:build unit

package secrets

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

func TestExpandStopsAtTheLimit(t *testing.T) {
	db := testutil.NewDatabaseForTest(t)
	wid := testutil.SeedWorkspace(t, db)
	m, err := New(Dependencies{DB: db, EncryptionKey: []byte("test-encryption-key")})
	require.NoError(t, err)
	in := &createInput{}
	in.Body.Name, in.Body.Value = "w", strings.Repeat("x", 1000)
	_, err = m.create(principal.WithPrincipal(t.Context(), principal.Principal{WorkspaceID: wid}), in)
	require.NoError(t, err)

	out, err := m.Expand(t.Context(), wid, "Bearer {{secret:w}}{{ secret:w }}", 2000)
	require.NoError(t, err)
	assert.Equal(t, "Bearer "+strings.Repeat("x", 2000), out)

	// A few KB of references would otherwise turn into gigabytes
	_, err = m.Expand(t.Context(), wid, strings.Repeat("{{secret:w}}", 3), 2000)
	require.True(t, apperror.IsCode(err, apperror.CodeUnsupported), err)
}
