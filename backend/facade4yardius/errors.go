// Package facade4yardius is the membership-scoped facade over yardius
// listings: every entry point runs inside the membership-gated module space
// worker (dal4spaceus) for the OWNING Space — non-members are rejected with
// facade.ErrUnauthorized before any read or write, which is also the module's
// owning-Space write boundary. Assetus records are consumed READ-ONLY
// (REQ assetus-write-boundary): the asset is loaded via the assetus Go module
// (dal4assetus) inside the publish transaction and never created, edited, or
// deleted here.
package facade4yardius

import "errors"

// ErrAssetNotFound is returned when the referenced Assetus asset does not
// exist under the owning Space's assetus module (which also covers assets
// owned by a different Space — a Listing may only be published by the Space
// that owns the asset).
var ErrAssetNotFound = errors.New("asset not found in the owning space's Assetus records")

// ErrAssetNotActive is returned when the asset's Assetus ownership status is
// not `active` — only actively owned assets can be listed.
var ErrAssetNotActive = errors.New("asset ownership status is not active")

// ErrListingVisibilityNotAllowed is returned when the requested listing
// visibility exceeds the asset's Assetus visibility ceiling
// (dbo4yardius.ListingVisibilityCeiling). The wrapping error message tells
// the user to raise the asset's visibility in Assetus first.
var ErrListingVisibilityNotAllowed = errors.New("listing visibility exceeds the asset's Assetus visibility ceiling")

// ErrAssetAlreadyListed is returned when the asset already has an OPEN
// listing. The wrapping error message names the existing open listing's ID.
var ErrAssetAlreadyListed = errors.New("asset already has an open listing")

// ErrListingNotFound is returned when the addressed listing does not exist
// under the owning Space's yardius module.
var ErrListingNotFound = errors.New("listing not found")

// ErrListingNotOpen is returned when an operation requires an open listing
// but the listing is already closed.
var ErrListingNotOpen = errors.New("listing is already closed")

// ErrListingNotCancellable is returned when a cancel is attempted at or after
// the point of no return (`borrowed` for borrow listings, `transferred` for
// give-aways).
var ErrListingNotCancellable = errors.New("listing can not be cancelled at its current state")
