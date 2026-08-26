package facade4yardius

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/random"
	"github.com/strongo/validation"
)

// requestIDLength is the length of a generated listing-request ID.
const requestIDLength = 9

// newRequestID generates a random listing-request ID.
func newRequestID() string {
	return random.ID(requestIDLength)
}

// RequestToBorrowRequest is the request to request-to-borrow a `borrow`
// Listing owned by another Space.
//
// Unlike PublishListingRequest/CancelListingRequest, the embedded
// dto4spaceus.SpaceRequest.SpaceID here is the REQUESTER's own Space (the
// caller must be a member of it) — NOT the Listing's owning Space, which is
// OwnerSpaceID. This is the mirror image of the owner-only facades: request
// is a requester-side operation.
type RequestToBorrowRequest struct {
	dto4spaceus.SpaceRequest

	// OwnerSpaceID is the Space that owns the Listing being requested.
	OwnerSpaceID coretypes.SpaceID `json:"ownerSpaceID"`

	ListingID string `json:"listingID"`
}

// Validate validates the request.
func (v RequestToBorrowRequest) Validate() error {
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
		return validation.NewErrBadRequestFieldValue("ownerSpaceID", "must differ from the requester's own spaceID")
	}
	return nil
}

// RequestToBorrowResponse returns the ID of the created request and the
// listing after the request was recorded.
type RequestToBorrowResponse struct {
	ID      string                  `json:"id"`
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// RequestToBorrow records a request to borrow a `borrow` Listing owned by
// another Space, appending the `request` entry to the listing's transaction
// log in the same transaction.
//
// Enforced here, per REQ borrow-request:
//   - the caller must be a member of the REQUESTER's Space (request.SpaceID)
//     — non-members are rejected with facade.ErrUnauthorized before any write,
//     mirroring the owning-Space write boundary used by publish/cancel, just
//     gated on the requester's Space instead;
//   - the caller must NOT be a member of the Listing's owning Space
//     (ErrOwningSpaceMemberCannotRequest) — the excluding-owner rule;
//   - the listing must be a `borrow` listing (ErrListingNotBorrowType) in
//     state `available` or `requested` (ErrListingNotRequestable) — once a
//     listing reaches `approved` no further requests are accepted.
//
// NOTE: visibility-based eligibility (whether the requester's Space is a
// befriended Space that can even SEE this listing per its
// dbo4yardius.ListingVisibility) is enforced by the discovery/read layer in a
// later task, not here.
func RequestToBorrow(ctx facade.ContextWithUser, request RequestToBorrowRequest) (response RequestToBorrowResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	requestID := newRequestID()
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			// The pre-transaction membership check inside
			// RunModuleSpaceWorkerWithUserCtx already confirmed the caller is
			// a member of the REQUESTER's Space (request.SpaceID). The
			// requester's own yardius module entry (params.SpaceModuleEntry)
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
					ErrOwningSpaceMemberCannotRequest, request.OwnerSpaceID)
			}

			listing := dbo4yardius.NewListingEntry(request.OwnerSpaceID, request.ListingID)
			if err = tx.Get(ctx, listing.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: listing %q does not exist in space %q",
						ErrListingNotFound, request.ListingID, request.OwnerSpaceID)
				}
				return fmt.Errorf("failed to read listing %q: %w", request.ListingID, err)
			}
			if listing.Data.Type != dbo4yardius.ListingTypeBorrow {
				return fmt.Errorf("%w: listing %q is a %q listing",
					ErrListingNotBorrowType, request.ListingID, listing.Data.Type)
			}
			if listing.Data.State != dbo4yardius.StateAvailable && listing.Data.State != dbo4yardius.StateRequested {
				return fmt.Errorf("%w: listing %q is %q",
					ErrListingNotRequestable, request.ListingID, listing.Data.State)
			}

			reqEntry := dbo4yardius.NewListingRequestEntry(request.OwnerSpaceID, request.ListingID, requestID)
			*reqEntry.Data = dbo4yardius.ListingRequestDbo{
				RequesterSpaceID:  string(request.SpaceID),
				RequesterMemberID: params.UserID(),
				Status:            dbo4yardius.RequestStatusPending,
				CreatedAt:         params.Started,
			}
			if err = reqEntry.Data.Validate(); err != nil {
				return fmt.Errorf("formed listing request is not valid: %w", err)
			}
			if err = tx.Insert(ctx, reqEntry.Record); err != nil {
				return fmt.Errorf("failed to insert listing request: %w", err)
			}

			// Append the request event to the listing's append-only
			// transaction log. This is a requester-side event: the acting
			// member is the requester's Space/user.
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventRequest,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.OwnerSpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// The first pending request moves the listing available → requested.
			if listing.Data.State == dbo4yardius.StateAvailable {
				listing.Data.State = dbo4yardius.StateRequested
				if err = tx.Update(ctx, listing.Key, []update.Update{
					update.ByFieldName("state", dbo4yardius.StateRequested),
				}); err != nil {
					return fmt.Errorf("failed to move listing %q to requested: %w", request.ListingID, err)
				}
			}

			response.ID = requestID
			response.Listing = listing.Data
			return nil
		})
	if err != nil {
		return RequestToBorrowResponse{}, err
	}
	return
}

// listAllRequests loads every request record under a listing (small N
// expected — a listing's pending-requests set is bounded by the number of
// befriended Spaces). Used by withdraw/approve/decline to find the other
// pending requests to leave untouched or auto-decline.
func listAllRequests(ctx context.Context, tx dal.ReadTransaction, ownerSpaceID coretypes.SpaceID, listingID string) ([]dbo4yardius.ListingRequestEntry, error) {
	q := dal.From(dbo4yardius.ListingRequestsCollectionRef(ownerSpaceID, listingID)).NewQuery().
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(dbo4yardius.RequestsCollection, reflect.String, new(dbo4yardius.ListingRequestDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to list requests of listing %q: %w", listingID, err)
	}
	entries := make([]dbo4yardius.ListingRequestEntry, 0, len(records))
	for _, rec := range records {
		var entry dbo4yardius.ListingRequestEntry
		entry.ID, _ = rec.Key().ID.(string)
		entry.Key = rec.Key()
		entry.Data = rec.Data().(*dbo4yardius.ListingRequestDbo)
		entry.Record = rec
		entries = append(entries, entry)
	}
	return entries, nil
}

// hasOtherPendingRequests reports whether a listing has any PENDING request
// other than excludeRequestID.
func hasOtherPendingRequests(ctx context.Context, tx dal.ReadTransaction, ownerSpaceID coretypes.SpaceID, listingID, excludeRequestID string) (bool, error) {
	all, err := listAllRequests(ctx, tx, ownerSpaceID, listingID)
	if err != nil {
		return false, err
	}
	for _, entry := range all {
		if entry.ID == excludeRequestID {
			continue
		}
		if entry.Data.IsPending() {
			return true, nil
		}
	}
	return false, nil
}
