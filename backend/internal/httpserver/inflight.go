package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/utils/shares"
)

const (
	// maxRequestsPerPerson is how many requests of one person a replica works on at once, over all their sessions and API tokens
	// A response stays in memory until its last byte is sent, so someone who reads many large ones slowly could otherwise fill it
	maxRequestsPerPerson = 20
	// requestWait is how long a request beyond that waits, which is far longer than the requests of a page that loads take
	requestWait = 10 * time.Second
)

var requests = shares.New(maxRequestsPerPerson)

type countedKey struct{}

// CountRequest counts a request towards what its person may have in flight, waiting for its turn if necessary, until the caller calls release
// The returned context marks the request as counted, so that a request made for it within this process, such as the one behind an MCP tool call, never waits for the request it belongs to
func CountRequest(ctx context.Context) (counted context.Context, release func(), err error) {
	// Requests without a person, such as webhook calls and sign-ins, have limits of their own
	person := principal.CallerID(ctx)
	if person == "" || ctx.Value(countedKey{}) != nil {
		return ctx, func() {}, nil
	}

	timeout := time.After(requestWait)
	for {
		release, ok := requests.Acquire(person)
		if ok {
			return context.WithValue(ctx, countedKey{}, true), release, nil
		}
		select {
		case <-time.After(20 * time.Millisecond):
		case <-timeout:
			return nil, nil, apperror.New(apperror.CodeRateLimited, http.StatusTooManyRequests, "Too many of your requests are still being answered, try again once they are done")
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

// countRequests is the middleware that applies CountRequest to an operation
func countRequests(ctx huma.Context, next func(huma.Context)) {
	counted, release, err := CountRequest(ctx.Context())
	if err != nil {
		WriteError(ctx, err)
		return
	}
	defer release()
	next(huma.WithContext(ctx, counted))
}
