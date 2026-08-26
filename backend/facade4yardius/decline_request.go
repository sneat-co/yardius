package facade4yardius

import (
	"context"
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

// DeclineRequestRequest is the request to decline one pending borrow request.
// This is an owner-side operation: SpaceRequest.SpaceID is the Listing's
// OWNING Space (mirroring CancelListingRequest).
type DeclineRequestRequest struct {
	dto4spaceus.SpaceRequest
	ListingID string `json:"listingID"`
	RequestID string `json:"requestID"`
}

// Validate validates the request.
func (v DeclineRequestRequest) Validate() error {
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

// DeclineRequestResponse returns the listing after the decline.
type DeclineRequestResponse struct {
	ID      string                  `json:"id"` // the declined request's ID
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// DeclineRequest declines one PENDING borrow request without approving
// another (REQ borrow-lifecycle): the request's status becomes `declined`,
// the `decline` entry is appended to the listing's transaction log, and the
// listing returns to `available` when no other pending requests remain
// (requested → available) — or stays `requested` while others are pending.
//
// Owner-only: membership of the owning Space is enforced by the module space
// worker (non-members — including the requester — are rejected with
// facade.ErrUnauthorized before any write).
func DeclineRequest(ctx facade.ContextWithUser, request DeclineRequestRequest) (response DeclineRequestResponse, err error) {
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

			reqEntry := dbo4yardius.NewListingRequestEntry(request.SpaceID, request.ListingID, request.RequestID)
			if err = tx.Get(ctx, reqEntry.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: request %q does not exist on listing %q",
						ErrRequestNotFound, request.RequestID, request.ListingID)
				}
				return fmt.Errorf("failed to read request %q: %w", request.RequestID, err)
			}
			if !reqEntry.Data.IsPending() {
				return fmt.Errorf("%w: request %q is %q",
					ErrRequestNotPending, request.RequestID, reqEntry.Data.Status)
			}
			allRequests, err := listAllRequests(ctx, tx, request.SpaceID, request.ListingID)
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

			if err = declineRequestEntry(ctx, tx, request.SpaceID, request.ListingID, reqEntry,
				params.Started, params.UserID()); err != nil {
				return err
			}

			// The listing returns to `available` when no other pending
			// requests remain; it stays `requested` while others are pending.
			if !othersPending {
				listing.Data.State = dbo4yardius.StateAvailable
				if err = tx.Update(ctx, listing.Key, []update.Update{
					update.ByFieldName("state", dbo4yardius.StateAvailable),
				}); err != nil {
					return fmt.Errorf("failed to return listing %q to available: %w", request.ListingID, err)
				}
			}

			response.ID = request.RequestID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return DeclineRequestResponse{}, err
	}
	return
}

// declineRequestEntry moves one PENDING request to `declined` and appends its
// `decline` log entry (one decline log entry per declined request, acting
// member = the owning-Space member driving the decline). Shared by
// DeclineRequest, the approve-one-auto-decline-rest sweep (ApproveRequest)
// and the cancel-declines-all-pending sweep (CancelListing).
func declineRequestEntry(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	ownerSpaceID coretypes.SpaceID,
	listingID string,
	reqEntry dbo4yardius.ListingRequestEntry,
	at time.Time,
	actingUserID string,
) error {
	reqEntry.Data.Status = dbo4yardius.RequestStatusDeclined
	if err := tx.Update(ctx, reqEntry.Key, []update.Update{
		update.ByFieldName("status", dbo4yardius.RequestStatusDeclined),
	}); err != nil {
		return fmt.Errorf("failed to decline request %q: %w", reqEntry.ID, err)
	}
	logEntry := &dbo4yardius.TransactionLogEntryDbo{
		Event:               dbo4yardius.EventDecline,
		At:                  at,
		ActingMemberSpaceID: string(ownerSpaceID),
		ActingMemberID:      actingUserID,
	}
	return appendTransactionLogEntry(ctx, tx, ownerSpaceID, listingID, logEntry)
}
