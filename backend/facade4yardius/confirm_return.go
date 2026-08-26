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

// ConfirmReturnRequest is the request to confirm that a borrowed Listing's
// asset has been returned. Owner-side operation: SpaceRequest.SpaceID is the
// Listing's OWNING Space (mirroring ApproveRequest / ConfirmHandover).
type ConfirmReturnRequest struct {
	dto4spaceus.SpaceRequest
	ListingID string `json:"listingID"`
}

// Validate validates the request.
func (v ConfirmReturnRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	return nil
}

// ConfirmReturnResponse returns the closed listing.
type ConfirmReturnResponse struct {
	ID      string                  `json:"id"`
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// ConfirmReturn completes the borrow machine's final leg
// (`borrowed → returned → closed`, REQ borrow-lifecycle): the `return` entry
// is appended to the listing's transaction log and the listing is closed,
// clearing the asset's single-open-listing index entry so it can be
// published again — all in one transaction.
//
// Design note — why the persisted state jumps straight to `closed`:
// dbo4yardius.BorrowStateTransitions legally allows `borrowed → returned`
// and then `returned → closed` as two hops, but dbo4yardius' autoCloseStates
// marks `returned` as an AUTO-CLOSE state, not a resting one (the same way
// give-away listings auto-close from `transferred`) — see
// dbo4yardius.IsCancellable's doc comment. There is no dedicated "closed"
// transaction-log event type (dbo4yardius.EventTypes has no such member), so
// the whole borrowed → returned → closed leg is recorded as exactly ONE
// `return` log entry (matching "one entry per event" in the transaction-log
// AC) and the `state` field is written directly to `closed` in this same
// transaction: there is no facade-observable moment at which a caller could
// read the listing back in a transient `returned` state, so persisting
// `returned` first and `closed` second within the one transaction would be
// unobservable and only adds a redundant write.
//
// Owner-only: membership of the owning Space is enforced by the module space
// worker (non-members — including the borrower — are rejected with
// facade.ErrUnauthorized before any write).
func ConfirmReturn(ctx facade.ContextWithUser, request ConfirmReturnRequest) (response ConfirmReturnResponse, err error) {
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
			if listing.Data.Type != dbo4yardius.ListingTypeBorrow {
				return fmt.Errorf("%w: listing %q is a %q listing",
					ErrListingNotBorrowType, request.ListingID, listing.Data.Type)
			}
			if listing.Data.State != dbo4yardius.StateBorrowed {
				return fmt.Errorf("%w: listing %q is %q",
					ErrListingNotAwaitingReturn, request.ListingID, listing.Data.State)
			}

			// Append the return event to the listing's append-only transaction
			// log BEFORE closing — see the func doc for why this single entry
			// covers the whole borrowed → returned → closed leg.
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventReturn,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.SpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// borrowed → closed (via the unobserved `returned` auto-close hop —
			// see func doc).
			listing.Data.State = dbo4yardius.StateClosed
			if err = tx.Update(ctx, listing.Key, []update.Update{
				update.ByFieldName("state", dbo4yardius.StateClosed),
			}); err != nil {
				return fmt.Errorf("failed to close listing %q after return: %w", request.ListingID, err)
			}

			// Clear the asset's single-open-listing index entry so publishing
			// the asset again after close is allowed (mirrors CancelListing —
			// per dbo4yardius.YardiusSpaceDbo's doc, "any lifecycle close"
			// clears this index, not just cancel).
			openListings := params.SpaceModuleEntry.Data.OpenListingIDByAssetID
			if openListings[listing.Data.AssetID] == request.ListingID {
				delete(openListings, listing.Data.AssetID)
				if params.SpaceModuleEntry.Record.Exists() {
					params.AddSpaceModuleUpdates(update.ByFieldName("openListingIDByAssetID", openListings))
				}
			}

			response.ID = request.ListingID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return ConfirmReturnResponse{}, err
	}
	return
}
