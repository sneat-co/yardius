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

// ConfirmHandoverRequest is the request to confirm that an approved
// `borrow` Listing's asset has been physically handed over to the approved
// requester. Owner-side operation: SpaceRequest.SpaceID is the Listing's
// OWNING Space (mirroring ApproveRequest / CancelListing).
type ConfirmHandoverRequest struct {
	dto4spaceus.SpaceRequest
	ListingID string `json:"listingID"`
}

// Validate validates the request.
func (v ConfirmHandoverRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	return nil
}

// ConfirmHandoverResponse returns the listing after the handover.
type ConfirmHandoverResponse struct {
	ID      string                  `json:"id"`
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// ConfirmHandover completes the borrow machine's second leg
// (`approved → borrowed`, REQ borrow-lifecycle): the `handover` entry is
// appended to the listing's transaction log and the listing moves
// approved → borrowed in one transaction.
//
// Owner-only: membership of the owning Space is enforced by the module space
// worker (non-members — including the approved requester — are rejected with
// facade.ErrUnauthorized before any write).
func ConfirmHandover(ctx facade.ContextWithUser, request ConfirmHandoverRequest) (response ConfirmHandoverResponse, err error) {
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
			if listing.Data.Type != dbo4yardius.ListingTypeBorrow {
				return fmt.Errorf("%w: listing %q is a %q listing",
					ErrListingNotBorrowType, request.ListingID, listing.Data.Type)
			}
			if listing.Data.State != dbo4yardius.StateApproved {
				return fmt.Errorf("%w: listing %q is %q",
					ErrListingNotAwaitingHandover, request.ListingID, listing.Data.State)
			}

			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventHandover,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.SpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// approved → borrowed.
			listing.Data.State = dbo4yardius.StateBorrowed
			if err = tx.Update(ctx, listing.Key, []update.Update{
				update.ByFieldName("state", dbo4yardius.StateBorrowed),
			}); err != nil {
				return fmt.Errorf("failed to move listing %q to borrowed: %w", request.ListingID, err)
			}

			response.ID = request.ListingID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return ConfirmHandoverResponse{}, err
	}
	return
}
