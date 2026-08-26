package facade4yardius

import (
	"fmt"
	"strings"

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

// WithdrawRequestRequest is the request to withdraw one's own pending borrow
// request. Like RequestToBorrowRequest, the embedded SpaceRequest.SpaceID is
// the REQUESTER's own Space; the Listing is addressed by
// OwnerSpaceID/ListingID/RequestID.
type WithdrawRequestRequest struct {
	dto4spaceus.SpaceRequest

	// OwnerSpaceID is the Space that owns the Listing the request targets.
	OwnerSpaceID coretypes.SpaceID `json:"ownerSpaceID"`

	ListingID string `json:"listingID"`
	RequestID string `json:"requestID"`
}

// Validate validates the request.
func (v WithdrawRequestRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(string(v.OwnerSpaceID)) == "" {
		return validation.NewErrRequestIsMissingRequiredField("ownerSpaceID")
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	if strings.TrimSpace(v.RequestID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("requestID")
	}
	return nil
}

// WithdrawRequestResponse returns the listing after the withdrawal.
type WithdrawRequestResponse struct {
	ID      string                  `json:"id"` // the withdrawn request's ID
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// WithdrawRequest withdraws the caller's own PENDING borrow request
// (REQ borrow-request): the request's status becomes `withdrawn` (it leaves
// the pending list but stays persisted for audit), the `withdraw` entry is
// appended to the listing's transaction log, and the listing returns to
// `available` when no other pending requests remain — all in one transaction.
//
// Only the requester may withdraw their own request: the caller must be a
// member of the request's Space (facade.ErrUnauthorized otherwise, via the
// module space worker) AND be the member who made the request
// (ErrNotRequestOwner otherwise).
func WithdrawRequest(ctx facade.ContextWithUser, request WithdrawRequestRequest) (response WithdrawRequestResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			// Membership of the requester's Space (request.SpaceID) was
			// enforced by RunModuleSpaceWorkerWithUserCtx before this worker.

			listing := dbo4yardius.NewListingEntry(request.OwnerSpaceID, request.ListingID)
			if err = tx.Get(ctx, listing.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: listing %q does not exist in space %q",
						ErrListingNotFound, request.ListingID, request.OwnerSpaceID)
				}
				return fmt.Errorf("failed to read listing %q: %w", request.ListingID, err)
			}

			reqEntry := dbo4yardius.NewListingRequestEntry(request.OwnerSpaceID, request.ListingID, request.RequestID)
			if err = tx.Get(ctx, reqEntry.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: request %q does not exist on listing %q",
						ErrRequestNotFound, request.RequestID, request.ListingID)
				}
				return fmt.Errorf("failed to read request %q: %w", request.RequestID, err)
			}

			// Only the requester may withdraw their own request.
			if reqEntry.Data.RequesterSpaceID != string(request.SpaceID) ||
				reqEntry.Data.RequesterMemberID != params.UserID() {
				return fmt.Errorf("%w: request %q was made by %s/%s",
					ErrNotRequestOwner, request.RequestID,
					reqEntry.Data.RequesterSpaceID, reqEntry.Data.RequesterMemberID)
			}
			if !reqEntry.Data.IsPending() {
				return fmt.Errorf("%w: request %q is %q",
					ErrRequestNotPending, request.RequestID, reqEntry.Data.Status)
			}
			allRequests, err := listAllRequests(ctx, tx, request.OwnerSpaceID, request.ListingID)
			if err != nil {
				return err
			}
			othersPending := false
			for _, other := range allRequests {
				if other.ID != request.RequestID && other.Data.IsPending() {
					othersPending = true
					break
				}
			}

			// The request leaves the pending list (status withdrawn); the
			// record itself stays for audit, like the transaction log.
			reqEntry.Data.Status = dbo4yardius.RequestStatusWithdrawn
			if err = tx.Update(ctx, reqEntry.Key, []update.Update{
				update.ByFieldName("status", dbo4yardius.RequestStatusWithdrawn),
			}); err != nil {
				return fmt.Errorf("failed to withdraw request %q: %w", request.RequestID, err)
			}

			// The withdrawal is logged: a requester-side event.
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventWithdraw,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.OwnerSpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// The listing returns to `available` when no other pending
			// requests remain (requested → available).
			if listing.Data.State == dbo4yardius.StateRequested {
				if !othersPending {
					listing.Data.State = dbo4yardius.StateAvailable
					if err = tx.Update(ctx, listing.Key, []update.Update{
						update.ByFieldName("state", dbo4yardius.StateAvailable),
					}); err != nil {
						return fmt.Errorf("failed to return listing %q to available: %w", request.ListingID, err)
					}
				}
			}

			response.ID = request.RequestID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return WithdrawRequestResponse{}, err
	}
	return
}
