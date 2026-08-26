package facade4yardius

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/validation"
)

// ClaimListingRequest is the request to claim a `giveaway` Listing owned by
// another Space.
//
// Mirrors RequestToBorrowRequest: the embedded dto4spaceus.SpaceRequest.SpaceID
// here is the CLAIMANT's own Space (the caller must be a member of it) — NOT
// the Listing's owning Space, which is OwnerSpaceID.
type ClaimListingRequest struct {
	dto4spaceus.SpaceRequest

	// OwnerSpaceID is the Space that owns the Listing being claimed.
	OwnerSpaceID coretypes.SpaceID `json:"ownerSpaceID"`

	ListingID string `json:"listingID"`
}

// Validate validates the request.
func (v ClaimListingRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(string(v.OwnerSpaceID)) == "" {
		return validation.NewErrRequestIsMissingRequiredField("ownerSpaceID")
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	if v.OwnerSpaceID == v.SpaceID {
		return validation.NewErrBadRequestFieldValue("ownerSpaceID", "must differ from the claimant's own spaceID")
	}
	return nil
}

// ClaimListingResponse returns the ID of the created claim and the listing
// after the claim was recorded.
type ClaimListingResponse struct {
	ID      string                  `json:"id"`
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// ClaimListing records a claim on a `giveaway` Listing owned by another
// Space, appending the `claim` entry to the listing's transaction log in the
// same transaction. Claims are persisted using the exact same
// dbo4yardius.ListingRequestDbo shape/storage as borrow requests
// (/spaces/{ownerSpaceID}/ext/yardius/listings/{listingID}/requests/{requestID})
// per dbo4yardius.ListingRequestDbo's doc comment.
//
// Enforced here, mirroring REQ borrow-request for the give-away lifecycle:
//   - the caller must be a member of the CLAIMANT's Space (request.SpaceID)
//     — non-members are rejected with facade.ErrUnauthorized before any
//     write, the owning-Space write boundary gated on the claimant's Space;
//   - the caller must NOT be a member of the Listing's owning Space
//     (ErrOwningSpaceMemberCannotClaim) — the excluding-owner rule;
//   - the listing must be a `giveaway` listing (ErrListingNotGiveawayType) in
//     state `available` (ErrListingNotClaimable). Unlike the borrow
//     lifecycle, give-away claims have no separate "requested" resting state
//     (dbo4yardius.GiveawayStates): multiple claims accumulate while the
//     listing stays `available`, and it only leaves `available` once the
//     owner selects one via SelectClaimant.
//
// NOTE: visibility-based eligibility (whether the claimant's Space is a
// befriended Space that can even SEE this listing per its
// dbo4yardius.ListingVisibility) is enforced by the discovery/read layer in a
// later task, not here — mirrors RequestToBorrow.
func ClaimListing(ctx facade.ContextWithUser, request ClaimListingRequest) (response ClaimListingResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	claimID := newRequestID()
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			// The pre-transaction membership check inside
			// RunModuleSpaceWorkerWithUserCtx already confirmed the caller is
			// a member of the CLAIMANT's Space (request.SpaceID). The
			// claimant's own yardius module entry (params.SpaceModuleEntry)
			// is not used by this operation.

			ownerSpace := dbo4spaceus.NewSpaceEntry(request.OwnerSpaceID)
			if err = tx.Get(ctx, ownerSpace.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: owning space %q not found", ErrListingNotFound, request.OwnerSpaceID)
				}
				return fmt.Errorf("failed to read owning space %q: %w", request.OwnerSpaceID, err)
			}
			if slices.Contains(ownerSpace.Data.UserIDs, params.UserID()) {
				return fmt.Errorf("%w: user is already a member of owning space %q",
					ErrOwningSpaceMemberCannotClaim, request.OwnerSpaceID)
			}

			listing := dbo4yardius.NewListingEntry(request.OwnerSpaceID, request.ListingID)
			if err = tx.Get(ctx, listing.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: listing %q does not exist in space %q",
						ErrListingNotFound, request.ListingID, request.OwnerSpaceID)
				}
				return fmt.Errorf("failed to read listing %q: %w", request.ListingID, err)
			}
			if listing.Data.Type != dbo4yardius.ListingTypeGiveaway {
				return fmt.Errorf("%w: listing %q is a %q listing",
					ErrListingNotGiveawayType, request.ListingID, listing.Data.Type)
			}
			if listing.Data.State != dbo4yardius.StateAvailable {
				return fmt.Errorf("%w: listing %q is %q",
					ErrListingNotClaimable, request.ListingID, listing.Data.State)
			}

			claimEntry := dbo4yardius.NewListingRequestEntry(request.OwnerSpaceID, request.ListingID, claimID)
			*claimEntry.Data = dbo4yardius.ListingRequestDbo{
				RequesterSpaceID:  string(request.SpaceID),
				RequesterMemberID: params.UserID(),
				Status:            dbo4yardius.RequestStatusPending,
				CreatedAt:         params.Started,
			}
			if err = claimEntry.Data.Validate(); err != nil {
				return fmt.Errorf("formed listing claim is not valid: %w", err)
			}
			if err = tx.Insert(ctx, claimEntry.Record); err != nil {
				return fmt.Errorf("failed to insert listing claim: %w", err)
			}

			// Append the claim event to the listing's append-only
			// transaction log. This is a claimant-side event: the acting
			// member is the claimant's Space/user.
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventClaim,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.OwnerSpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// Unlike RequestToBorrow, a claim never moves the listing off
			// `available` — it stays available (accumulating further claims)
			// until the owner selects one via SelectClaimant.

			response.ID = claimID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return ClaimListingResponse{}, err
	}
	return
}
