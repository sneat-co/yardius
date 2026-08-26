package facade4yardius

import (
	"fmt"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/validation"
)

// CancelListingRequest is the request to cancel an open Listing of a Space.
type CancelListingRequest struct {
	dto4spaceus.SpaceRequest
	ListingID string `json:"listingID"`
}

// Validate validates the request.
func (v CancelListingRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	return nil
}

// CancelListingResponse returns the closed listing.
type CancelListingResponse struct {
	ID      string                  `json:"id"`
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// declinePendingRequests declines all pending requests/claims of a listing
// being cancelled, per REQ owner-cancel: every PENDING request moves to
// `declined` with one `decline` log entry each (acting member = the
// cancelling owner), inside the same transaction as the cancel.
func declinePendingRequests(
	ctx facade.ContextWithUser,
	tx dal.ReadwriteTransaction,
	spaceID coretypes.SpaceID,
	listing dbo4yardius.ListingEntry,
	at time.Time,
	actingUserID string,
) error {
	requests, err := listAllRequests(ctx, tx, spaceID, listing.ID)
	if err != nil {
		return err
	}
	for _, reqEntry := range requests {
		if !reqEntry.Data.IsPending() {
			continue
		}
		if err = declineRequestEntry(ctx, tx, spaceID, listing.ID, reqEntry, at, actingUserID); err != nil {
			return err
		}
	}
	return nil
}

// CancelListing cancels an open Listing of a Space: allowed while the listing
// is open and before `borrowed` / `transferred` (per REQ owner-cancel). It
// declines all pending requests/claims (see declinePendingRequests), moves
// the listing to `closed`, appends
// the `cancel` entry to the listing's transaction log, and clears the asset's
// single-open-listing index entry so the asset can be published again — all
// in one transaction.
//
// Membership of the owning Space is enforced by the module space worker
// (non-members are rejected with facade.ErrUnauthorized before any write).
func CancelListing(ctx facade.ContextWithUser, request CancelListingRequest) (response CancelListingResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			if err = params.GetRecords(ctx, tx); err != nil {
				return fmt.Errorf("failed to load space module records: %w", err)
			}

			listing := dbo4yardius.NewListingEntry(request.SpaceID, request.ListingID)
			if err = tx.Get(ctx, listing.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: listing %q does not exist in space %q",
						ErrListingNotFound, request.ListingID, request.SpaceID)
				}
				return fmt.Errorf("failed to read listing %q: %w", request.ListingID, err)
			}

			if !listing.Data.IsOpen() {
				return fmt.Errorf("%w: listing %q", ErrListingNotOpen, request.ListingID)
			}
			if !dbo4yardius.IsCancellable(listing.Data.Type, listing.Data.State) {
				return fmt.Errorf("%w: %s listing %q is %q — cancellation is only allowed before %q",
					ErrListingNotCancellable, listing.Data.Type, request.ListingID, listing.Data.State,
					pointOfNoReturn(listing.Data.Type))
			}

			// Cancellation declines all pending requests/claims, one decline
			// log entry each.
			if err = declinePendingRequests(ctx, tx, request.SpaceID, listing, params.Started, params.UserID()); err != nil {
				return fmt.Errorf("failed to decline pending requests: %w", err)
			}

			// Close the listing.
			listing.Data.State = dbo4yardius.StateClosed
			if err = tx.Update(ctx, listing.Key, []update.Update{
				update.ByFieldName("state", dbo4yardius.StateClosed),
			}); err != nil {
				return fmt.Errorf("failed to close listing %q: %w", request.ListingID, err)
			}

			// Append the cancel event to the listing's append-only transaction
			// log in the same transaction.
			//
			// ActingMemberID: the acting user's ID for now (assetus history
			// ActorRef precedent); resolving it to the contactus member ID of
			// the acting user within the owning Space lands with the sneat-go
			// mount.
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventCancel,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.SpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// Clear the asset's single-open-listing index entry so publishing
			// the asset again after close is allowed.
			openListings := params.SpaceModuleEntry.Data.OpenListingIDByAssetID
			if openListings[listing.Data.AssetID] == request.ListingID {
				delete(openListings, listing.Data.AssetID)
				if params.SpaceModuleEntry.Record.Exists() {
					// The whole (small) index map is rewritten: dalgo has no
					// portable delete-map-key update across adapters.
					params.AddSpaceModuleUpdates(update.ByFieldName("openListingIDByAssetID", openListings))
				}
			}

			response.ID = request.ListingID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return CancelListingResponse{}, err
	}
	return
}

// pointOfNoReturn names the state from which a listing of the given type can
// no longer be cancelled (used in ErrListingNotCancellable messages).
func pointOfNoReturn(t dbo4yardius.ListingType) dbo4yardius.ListingState {
	if t == dbo4yardius.ListingTypeGiveaway {
		return dbo4yardius.StateTransferred
	}
	return dbo4yardius.StateBorrowed
}
