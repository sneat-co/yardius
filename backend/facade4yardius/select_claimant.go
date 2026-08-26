package facade4yardius

import (
	"fmt"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/validation"
)

// SelectClaimantRequest is the request to select exactly one pending claim on
// a `giveaway` Listing. This is an owner-side operation: SpaceRequest.SpaceID
// is the Listing's OWNING Space (mirroring ApproveRequestRequest).
type SelectClaimantRequest struct {
	dto4spaceus.SpaceRequest
	ListingID string `json:"listingID"`
	ClaimID   string `json:"claimID"`
}

// Validate validates the request.
func (v SelectClaimantRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	if strings.TrimSpace(v.ClaimID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("claimID")
	}
	return nil
}

// SelectClaimantResponse returns the listing after the selection and the IDs
// of the other pending claims that were auto-declined by it.
type SelectClaimantResponse struct {
	ID               string                  `json:"id"` // the selected claim's ID
	Listing          *dbo4yardius.ListingDbo `json:"listing"`
	DeclinedClaimIDs []string                `json:"declinedClaimIDs,omitempty"`
}

// SelectClaimant selects exactly one PENDING claim on a `giveaway` Listing
// (mirrors ApproveRequest for the give-away lifecycle): the selected claim's
// status becomes `approved`, EVERY other pending claim is automatically
// declined (one `decline` log entry each, acting member = the selecting
// owner), an `approve` entry is appended to the listing's transaction log
// (the request/claim record shape is shared per
// dbo4yardius.ListingRequestDbo's doc comment, so the same `approve` event
// type covers both "approve one borrow request" and "select one claimant"),
// and the listing moves `available → claimed` — all in one transaction.
//
// Unlike ApproveRequest (which requires the listing to already be
// `requested`), give-away claims accumulate while the listing stays
// `available` (dbo4yardius.GiveawayStates has no separate accumulating
// state), so SelectClaimant's precondition is `available` with at least one
// pending claim. Once `claimed`, no further claims are accepted
// (ClaimListing rejects with ErrListingNotClaimable).
//
// Owner-only: membership of the owning Space is enforced by the module space
// worker (non-members — including any claimant — are rejected with
// facade.ErrUnauthorized before any write).
func SelectClaimant(ctx facade.ContextWithUser, request SelectClaimantRequest) (response SelectClaimantResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			listing := dbo4yardius.NewListingEntry(request.SpaceID, request.ListingID)
			if err = tx.Get(ctx, listing.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: listing %q does not exist in space %q",
						ErrListingNotFound, request.ListingID, request.SpaceID)
				}
				return fmt.Errorf("failed to read listing %q: %w", request.ListingID, err)
			}
			if listing.Data.Type != dbo4yardius.ListingTypeGiveaway {
				return fmt.Errorf("%w: listing %q is a %q listing",
					ErrListingNotGiveawayType, request.ListingID, listing.Data.Type)
			}
			if listing.Data.State != dbo4yardius.StateAvailable {
				return fmt.Errorf("%w: listing %q is %q",
					ErrListingNotAwaitingClaimSelection, request.ListingID, listing.Data.State)
			}

			// Load ALL claims in one sweep: the selected one and every other
			// pending one to auto-decline.
			claims, err := listAllRequests(ctx, tx, request.SpaceID, request.ListingID)
			if err != nil {
				return err
			}
			var selected *dbo4yardius.ListingRequestEntry
			for i := range claims {
				if claims[i].ID == request.ClaimID {
					selected = &claims[i]
					break
				}
			}
			if selected == nil {
				return fmt.Errorf("%w: claim %q does not exist on listing %q",
					ErrRequestNotFound, request.ClaimID, request.ListingID)
			}
			if !selected.Data.IsPending() {
				return fmt.Errorf("%w: claim %q is %q",
					ErrRequestNotPending, request.ClaimID, selected.Data.Status)
			}

			// Select exactly one.
			selected.Data.Status = dbo4yardius.RequestStatusApproved
			if err = tx.Update(ctx, selected.Key, []update.Update{
				update.ByFieldName("status", dbo4yardius.RequestStatusApproved),
			}); err != nil {
				return fmt.Errorf("failed to select claim %q: %w", request.ClaimID, err)
			}
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventApprove,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.SpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// Auto-decline every OTHER pending claim, one decline log entry
			// each (acting member = the selecting owner).
			for _, other := range claims {
				if other.ID == request.ClaimID || !other.Data.IsPending() {
					continue
				}
				if err = declineRequestEntry(ctx, tx, request.SpaceID, request.ListingID, other,
					params.Started, params.UserID()); err != nil {
					return err
				}
				response.DeclinedClaimIDs = append(response.DeclinedClaimIDs, other.ID)
			}

			// available → claimed: from here no further claims are accepted.
			listing.Data.State = dbo4yardius.StateClaimed
			if err = tx.Update(ctx, listing.Key, []update.Update{
				update.ByFieldName("state", dbo4yardius.StateClaimed),
			}); err != nil {
				return fmt.Errorf("failed to move listing %q to claimed: %w", request.ListingID, err)
			}

			response.ID = request.ClaimID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return SelectClaimantResponse{}, err
	}
	return
}
