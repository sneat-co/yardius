// Sentinel errors owned by the give-away domain (ClaimListing /
// SelectClaimant / CompleteGiveaway). Mirrors the naming and shape of the
// borrow-lifecycle sentinels in errors.go, which this domain reuses read-only
// where the semantics are genuinely shared (ErrListingNotFound,
// ErrRequestNotFound, ErrRequestNotPending — the request/claim record shape
// is shared per dbo4yardius.ListingRequestDbo's doc comment).
package facade4yardius

import "errors"

// ErrListingNotGiveawayType is returned when a claim/select-claimant/
// complete-giveaway operation targets a listing whose type is not `giveaway`
// (the borrow lifecycle uses the request/approve/handover/return facades
// instead).
var ErrListingNotGiveawayType = errors.New("listing is not a give-away listing")

// ErrListingNotClaimable is returned when ClaimListing targets a listing that
// is not `available`. Unlike the borrow lifecycle, give-away claims have no
// separate accumulating "requested" state (dbo4yardius.GiveawayStates) — a
// listing accepts further claims only while it stays `available`; once the
// owner selects a claimant (state `claimed`) or beyond, no further claims are
// accepted.
var ErrListingNotClaimable = errors.New("listing is not open for give-away claims")

// ErrOwningSpaceMemberCannotClaim is returned when the acting user is a
// member of the Listing's owning Space (mirrors ErrOwningSpaceMemberCannotRequest:
// claimants are excluded from the owning Space).
var ErrOwningSpaceMemberCannotClaim = errors.New("members of the owning space cannot claim their own listing")

// ErrListingNotAwaitingClaimSelection is returned when SelectClaimant is
// attempted on a listing that is not `available` (no pending claims to
// decide, or a claimant has already been selected).
var ErrListingNotAwaitingClaimSelection = errors.New("listing is not awaiting a claim selection")

// ErrListingNotClaimed is returned when CompleteGiveaway is attempted on a
// listing that is not `claimed` (a claimant must be selected via
// SelectClaimant first).
var ErrListingNotClaimed = errors.New("listing is not claimed")

// ErrAssetTransferFailed wraps a failure returned by the Assetus
// ownership-transfer invocation (facade4assetus.TransferAsset) inside
// CompleteGiveaway. Per REQ giveaway-transfer-failure-stays-claimed: on this
// error the Listing MUST remain `claimed` — CompleteGiveaway invokes the
// transfer BEFORE making any Yardius write, so a transfer failure leaves no
// partial Yardius write to roll back.
var ErrAssetTransferFailed = errors.New("assetus ownership transfer failed")
