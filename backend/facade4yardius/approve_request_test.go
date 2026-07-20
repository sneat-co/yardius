package facade4yardius

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// newApproveRequest builds an ApproveRequestRequest for the owning testSpaceID.
func newApproveRequest(listingID, requestID string) ApproveRequestRequest {
	return ApproveRequestRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ListingID:    listingID,
		RequestID:    requestID,
	}
}

// Verifies: yardius/yardius-mvp#ac:approve-selects-one. With pending requests
// from members of two different befriended Spaces, approving one request
// auto-declines the other (one decline log entry each), moves the listing
// requested → approved, and no further requests are accepted.
func TestApproveRequest_ApprovesOneAndDeclinesRest(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	second := mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)

	response, err := ApproveRequest(userCtx(ctx, testUserID), newApproveRequest(listingID, first.ID))
	if err != nil {
		t.Fatalf("ApproveRequest() error: %v", err)
	}
	if response.ID != first.ID {
		t.Errorf("response.ID = %q, want %q", response.ID, first.ID)
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateApproved {
		t.Errorf("response listing = %+v, want state approved", response.Listing)
	}
	if !slices.Equal(response.DeclinedRequestIDs, []string{second.ID}) {
		t.Errorf("declinedRequestIDs = %v, want [%s]", response.DeclinedRequestIDs, second.ID)
	}

	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateApproved {
		t.Errorf("stored listing state = %q, want approved", got)
	}
	if got := readRequest(t, db, listingID, first.ID).Status; got != dbo4yardius.RequestStatusApproved {
		t.Errorf("approved request status = %q, want approved", got)
	}
	// The other request is automatically declined.
	if got := readRequest(t, db, listingID, second.ID).Status; got != dbo4yardius.RequestStatusDeclined {
		t.Errorf("other request status = %q, want auto-declined", got)
	}

	// Log: publish, request, request, approve + one decline per auto-declined
	// request. The approve/decline acting member is the approving owner.
	log := readLog(t, db, testSpaceID, listingID)
	if got := countEvents(log, dbo4yardius.EventApprove); got != 1 {
		t.Errorf("log has %d approve events, want 1", got)
	}
	if got := countEvents(log, dbo4yardius.EventDecline); got != 1 {
		t.Errorf("log has %d decline events, want 1 (one per auto-declined request)", got)
	}
	for _, entry := range log {
		if entry.Event == dbo4yardius.EventApprove || entry.Event == dbo4yardius.EventDecline {
			if entry.ActingMemberSpaceID != string(testSpaceID) || entry.ActingMemberID != testUserID {
				t.Errorf("%s acting member = %s/%s, want the approving owner %s/%s",
					entry.Event, entry.ActingMemberSpaceID, entry.ActingMemberID, testSpaceID, testUserID)
			}
		}
	}

	// No further requests are accepted once approved.
	const lateSpaceID coretypes.SpaceID = "spaceLate"
	seedSpace(t, db, lateSpaceID, "userLate")
	_, err = RequestToBorrow(userCtx(ctx, "userLate"), newBorrowRequest(lateSpaceID, listingID))
	if !errors.Is(err, ErrListingNotRequestable) {
		t.Errorf("expected ErrListingNotRequestable after approval, got: %v", err)
	}
}

// Verifies: yardius/yardius-mvp#ac:non-owner-cannot-drive-lifecycle. Approve
// is owner-only: the requester (including approving their own request),
// another requester, and a total stranger are all rejected as unauthorized
// with the listing state and every request status unchanged.
func TestApproveRequest_OwnerOnlyMatrix(t *testing.T) {
	for _, actorUserID := range []string{requesterUserY, requesterUserZ, nonMemberUserID} {
		t.Run("actor "+actorUserID, func(t *testing.T) {
			ctx, db, listingID := setupBorrowListing(t)
			first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
			second := mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)

			_, err := ApproveRequest(userCtx(ctx, actorUserID), newApproveRequest(listingID, first.ID))
			if !errors.Is(err, facade.ErrUnauthorized) {
				t.Errorf("expected ErrUnauthorized, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
				t.Errorf("listing state = %q, want unchanged requested", got)
			}
			for _, requestID := range []string{first.ID, second.ID} {
				if got := readRequest(t, db, listingID, requestID).Status; got != dbo4yardius.RequestStatusPending {
					t.Errorf("request %q status = %q, want unchanged pending", requestID, got)
				}
			}
		})
	}
}

// Approve is legal only while the listing is `requested`.
func TestApproveRequest_ListingStateMatrix(t *testing.T) {
	for _, state := range []dbo4yardius.ListingState{
		dbo4yardius.StateAvailable,
		dbo4yardius.StateApproved,
		dbo4yardius.StateBorrowed,
		dbo4yardius.StateReturned,
		dbo4yardius.StateClosed,
	} {
		t.Run(string(state), func(t *testing.T) {
			ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
			const listingID = "listing1"
			seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
				AssetID:    "asset1",
				Type:       dbo4yardius.ListingTypeBorrow,
				State:      state,
				Visibility: dbo4yardius.ListingVisibilityFriends,
				CreatedAt:  time.Now(),
				CreatedBy:  testUserID,
			})

			_, err := ApproveRequest(userCtx(ctx, testUserID), newApproveRequest(listingID, "request1"))
			if !errors.Is(err, ErrListingNotAwaitingApproval) {
				t.Fatalf("expected ErrListingNotAwaitingApproval, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != state {
				t.Errorf("listing state = %q, want unchanged %q", got, state)
			}
		})
	}
}

// A withdrawn request cannot be approved (while another keeps the listing
// `requested`).
func TestApproveRequest_WithdrawnRequestRejected(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)
	if _, err := WithdrawRequest(userCtx(ctx, requesterUserY), newWithdrawRequest(requesterSpaceY, listingID, first.ID)); err != nil {
		t.Fatalf("WithdrawRequest() error: %v", err)
	}

	_, err := ApproveRequest(userCtx(ctx, testUserID), newApproveRequest(listingID, first.ID))
	if !errors.Is(err, ErrRequestNotPending) {
		t.Errorf("expected ErrRequestNotPending, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
		t.Errorf("listing state = %q, want unchanged requested", got)
	}
}

func TestApproveRequest_RequestNotFound(t *testing.T) {
	ctx, _, listingID := setupBorrowListing(t)
	mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)

	_, err := ApproveRequest(userCtx(ctx, testUserID), newApproveRequest(listingID, "no-such-request"))
	if !errors.Is(err, ErrRequestNotFound) {
		t.Errorf("expected ErrRequestNotFound, got: %v", err)
	}
}

func TestApproveRequest_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]ApproveRequestRequest{
		"missing spaceID":   {ListingID: "listing1", RequestID: "request1"},
		"missing listingID": {SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, RequestID: "request1"},
		"missing requestID": {SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ListingID: "listing1"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ApproveRequest(userCtx(ctx, testUserID), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
