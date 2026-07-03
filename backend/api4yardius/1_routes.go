package api4yardius

import (
	"net/http"

	"github.com/sneat-co/sneat-go-core/extension"
)

// RegisterHttpRoutes registers the yardius HTTP routes. Called by the sneat-go
// yardius module during server bootstrap.
func RegisterHttpRoutes(handle extension.HTTPHandleFunc) {
	// Backend-mediated relationship-aware discovery: friend edges are resolved
	// server-side, so clients never read foreign-space yardius records directly.
	handle(http.MethodGet, "/v0/yardius/available_listings", httpGetAvailableListings)
}
