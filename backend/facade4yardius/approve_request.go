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

// ApproveRequestRequest is the request to approve one pending borrow request.
// This is an owner-side operation: SpaceRequest.SpaceID is the Listing's
// OWNING Space (mirroring CancelListingRequest).
type ApproveRequestRequest struct {
	dto4spaceus.SpaceRequest
	ListingID string `json:"listingID"`
	RequestID string `json:"requestID"`
}

// Validate validates the request.
func (v ApproveRequestRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	if strings.TrimSpace(v.RequestID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("requestID")
	}
	return nil
}

// ApproveRequestResponse returns the listing after the approval and the IDs
// of the other pending requests that were auto-declined by it.
type ApproveRequestResponse struct {
	ID                 string                  `json:"id"` // the approved request's ID
	Listing            *dbo4yardius.ListingDbo `json:"listing"`
	DeclinedRequestIDs []string                `json:"declinedRequestIDs,omitempty"`
}

// ApproveRequest approves exactly one PENDING borrow request
// (REQ borrow-lifecycle): the selected request's status becomes `approved`,
// EVERY other pending request is automatically declined (one `decline` log
// entry each, acting member = the approving owner), the `approve` entry is
// appended to the listing's transaction log, and the listing moves
// `requested → approved` — all in one transaction. Once `approved`, no
// further requests are accepted (RequestToBorrow rejects with
// ErrListingNotRequestable).
//
// Owner-only: membership of the owning Space is enforced by the module space
// worker (non-members — including the requester — are rejected with
// facade.ErrUnauthorized before any write).
func ApproveRequest(ctx facade.ContextWithUser, request ApproveRequestRequest) (response ApproveRequestResponse, err error) {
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
			if listing.Data.State != dbo4yardius.StateRequested {
				return fmt.Errorf("%w: listing %q is %q",
					ErrListingNotAwaitingApproval, request.ListingID, listing.Data.State)
			}

			// Load ALL requests in one sweep: the selected one to approve and
			// every other pending one to auto-decline.
			requests, err := listAllRequests(ctx, tx, request.SpaceID, request.ListingID)
			if err != nil {
				return err
			}
			var selected *dbo4yardius.ListingRequestEntry
			for i := range requests {
				if requests[i].ID == request.RequestID {
					selected = &requests[i]
					break
				}
			}
			if selected == nil {
				return fmt.Errorf("%w: request %q does not exist on listing %q",
					ErrRequestNotFound, request.RequestID, request.ListingID)
			}
			if !selected.Data.IsPending() {
				return fmt.Errorf("%w: request %q is %q",
					ErrRequestNotPending, request.RequestID, selected.Data.Status)
			}

			// Approve exactly one.
			selected.Data.Status = dbo4yardius.RequestStatusApproved
			if err = tx.Update(ctx, selected.Key, []update.Update{
				update.ByFieldName("status", dbo4yardius.RequestStatusApproved),
			}); err != nil {
				return fmt.Errorf("failed to approve request %q: %w", request.RequestID, err)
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

			// Auto-decline every OTHER pending request, one decline log entry
			// each (acting member = the approving owner).
			for _, other := range requests {
				if other.ID == request.RequestID || !other.Data.IsPending() {
					continue
				}
				if err = declineRequestEntry(ctx, tx, request.SpaceID, request.ListingID, other,
					params.Started, params.UserID()); err != nil {
					return err
				}
				response.DeclinedRequestIDs = append(response.DeclinedRequestIDs, other.ID)
			}

			// requested → approved: from here no further requests are accepted.
			listing.Data.State = dbo4yardius.StateApproved
			if err = tx.Update(ctx, listing.Key, []update.Update{
				update.ByFieldName("state", dbo4yardius.StateApproved),
			}); err != nil {
				return fmt.Errorf("failed to move listing %q to approved: %w", request.ListingID, err)
			}

			response.ID = request.RequestID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return ApproveRequestResponse{}, err
	}
	return
}
