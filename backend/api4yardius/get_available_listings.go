// Package api4yardius exposes the yardius HTTP endpoints mounted into sneat-go.
// Handlers are thin: they authenticate the request, delegate to facade4yardius,
// and marshal the result. All business logic lives in facade4yardius.
package api4yardius

import (
	"net/http"

	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
	"github.com/sneat-co/yardius/backend/facade4yardius"
)

// getAvailableListings is a facade seam for testing.
var getAvailableListings = facade4yardius.GetAvailableListings

// httpGetAvailableListings returns the listings available to the authenticated
// caller across their member Spaces and those Spaces' direct friend edges
// (yardius/yardius-mvp#ac:listings-endpoint-scope). This is the backend-mediated
// discovery path: friend edges are resolved server-side, so the client never
// reads foreign-space yardius records directly (yardius/yardius-mvp#ac:no-direct-foreign-reads).
// The caller is resolved from the auth token; no request body is expected.
func httpGetAvailableListings(w http.ResponseWriter, r *http.Request) {
	ctx, err := apicore.VerifyRequestAndCreateUserContext(w, r, verify.NoContentAuthRequired)
	if err != nil {
		return
	}
	response, err := getAvailableListings(ctx, facade4yardius.GetAvailableListingsRequest{})
	apicore.ReturnJSON(ctx, w, r, http.StatusOK, err, &response)
}
