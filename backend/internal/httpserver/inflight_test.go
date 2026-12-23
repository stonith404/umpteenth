//go:build unit

package httpserver

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/stretchr/testify/assert"

	"github.com/stonith404/umpteenth/backend/internal/principal"
)

func TestOnePersonCannotFillTheServerWithRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, api := humatest.New(t)
		signIn := huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
			next(huma.WithContext(ctx, principal.WithPrincipal(ctx.Context(), principal.Principal{UserID: ctx.Header("X-User"), TokenCreatorID: ctx.Header("X-Token-Of")})))
		}}
		finish := make(chan struct{})
		Register(api, Operation("slow", http.MethodGet, "/slow"), signIn, func(context.Context, *struct{}) (*struct{}, error) {
			<-finish
			return nil, nil
		})
		Register(api, Operation("quick", http.MethodGet, "/quick"), signIn, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
		for range maxRequestsPerPerson {
			go api.Get("/slow", "X-User: ada")
		}
		synctest.Wait()

		// A person at their limit is refused in the end, with an API token of theirs too, while everyone else and requests without a person go through
		assert.Equal(t, http.StatusTooManyRequests, api.Get("/quick", "X-User: ada").Code)
		assert.Equal(t, http.StatusTooManyRequests, api.Get("/quick", "X-Token-Of: ada").Code)
		assert.Equal(t, http.StatusNoContent, api.Get("/quick", "X-User: bob").Code)
		assert.Equal(t, http.StatusNoContent, api.Get("/quick").Code)

		// A request that waits is answered as soon as another one is done
		status := make(chan int)
		go func() { status <- api.Get("/quick", "X-User: ada").Code }()
		synctest.Wait()
		close(finish)
		assert.Equal(t, http.StatusNoContent, <-status)
	})
}
