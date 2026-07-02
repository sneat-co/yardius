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

// ErrListingNotBorrowType is returned when a borrow-request/approve/decline
// operation targets a listing whose type is not `borrow` (REQ borrow-request
// / REQ borrow-lifecycle apply only to borrow listings; give-away listings
// use the claim lifecycle instead).
var ErrListingNotBorrowType = errors.New("listing is not a borrow listing")

// ErrListingNotRequestable is returned when RequestToBorrow targets a listing
// that is not `available` or `requested` (REQ borrow-request: a listing
// already `approved` or beyond no longer accepts further requests).
var ErrListingNotRequestable = errors.New("listing is not open for borrow requests")

// ErrOwningSpaceMemberCannotRequest is returned when the acting user is a
// member of the Listing's owning Space (REQ borrow-request: requesters are
// excluded from the owning Space).
var ErrOwningSpaceMemberCannotRequest = errors.New("members of the owning space cannot request their own listing")

// ErrRequestNotFound is returned when the addressed listing request does not
// exist under the listing.
var ErrRequestNotFound = errors.New("listing request not found")

// ErrRequestNotPending is returned when withdraw/approve/decline is attempted
// on a request that is no longer pending (already approved, declined, or
// withdrawn).
var ErrRequestNotPending = errors.New("listing request is not pending")

// ErrNotRequestOwner is returned when withdraw is attempted by someone other
// than the member who made the request (REQ borrow-request: only the
// requester may withdraw their own pending request).
var ErrNotRequestOwner = errors.New("only the requester may withdraw their own request")

// ErrListingNotAwaitingApproval is returned when approve/decline is attempted
// on a listing that is not `requested` (no pending requests to decide).
var ErrListingNotAwaitingApproval = errors.New("listing is not awaiting a request decision")
