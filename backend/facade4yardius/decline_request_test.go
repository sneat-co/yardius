package facade4yardius

import (
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// newDeclineRequest builds a DeclineRequestRequest for the owning testSpaceID.
func newDeclineRequest(listingID, requestID string) DeclineRequestRequest {
	return DeclineRequestRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ListingID:    listingID,
		RequestID:    requestID,
	}
}

// Declining the only pending request returns the listing to `available`
// (requested → available) and logs the decline.
func TestDeclineRequest_LastPendingReturnsListingToAvailable(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	requested := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)

	response, err := DeclineRequest(userCtx(ctx, testUserID), newDeclineRequest(listingID, requested.ID))
	if err != nil {
		t.Fatalf("DeclineRequest() error: %v", err)
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateAvailable {
		t.Errorf("response listing = %+v, want state available", response.Listing)
	}
	if got := readRequest(t, db, listingID, requested.ID).Status; got != dbo4yardius.RequestStatusDeclined {
		t.Errorf("request status = %q, want declined", got)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want available", got)
	}

	log := readLog(t, db, testSpaceID, listingID)
	if got := eventsOf(log); len(got) != 3 || got[2] != dbo4yardius.EventDecline {
		t.Fatalf("log events = %v, want [publish request decline]", got)
	}
	if log[2].ActingMemberSpaceID != string(testSpaceID) || log[2].ActingMemberID != testUserID {
		t.Errorf("decline acting member = %s/%s, want the owner %s/%s",
			log[2].ActingMemberSpaceID, log[2].ActingMemberID, testSpaceID, testUserID)
	}
}

// While another request is still pending, declining one keeps the listing in
// `requested` and the other request pending.
func TestDeclineRequest_KeepsRequestedWhileOthersPending(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	second := mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)

	if _, err := DeclineRequest(userCtx(ctx, testUserID), newDeclineRequest(listingID, first.ID)); err != nil {
		t.Fatalf("DeclineRequest() error: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
		t.Errorf("listing state = %q, want still requested", got)
	}
	if got := readRequest(t, db, listingID, second.ID).Status; got != dbo4yardius.RequestStatusPending {
		t.Errorf("other request status = %q, want still pending", got)
	}
}

// Verifies: yardius/yardius-mvp#ac:non-owner-cannot-drive-lifecycle. Decline
// is owner-only: the requester (declining their own request), another
// requester, and a total stranger are all rejected as unauthorized with the
// listing state and request status unchanged.
func TestDeclineRequest_OwnerOnlyMatrix(t *testing.T) {
	for _, actorUserID := range []string{requesterUserY, requesterUserZ, nonMemberUserID} {
		t.Run("actor "+actorUserID, func(t *testing.T) {
			ctx, db, listingID := setupBorrowListing(t)
			requested := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)

			_, err := DeclineRequest(userCtx(ctx, actorUserID), newDeclineRequest(listingID, requested.ID))
			if !errors.Is(err, facade.ErrUnauthorized) {
				t.Errorf("expected ErrUnauthorized, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
				t.Errorf("listing state = %q, want unchanged requested", got)
			}
			if got := readRequest(t, db, listingID, requested.ID).Status; got != dbo4yardius.RequestStatusPending {
				t.Errorf("request status = %q, want unchanged pending", got)
			}
		})
	}
}

// Decline is legal only while the listing is `requested`.
func TestDeclineRequest_ListingStateMatrix(t *testing.T) {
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

			_, err := DeclineRequest(userCtx(ctx, testUserID), newDeclineRequest(listingID, "request1"))
			if !errors.Is(err, ErrListingNotAwaitingApproval) {
				t.Fatalf("expected ErrListingNotAwaitingApproval, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != state {
				t.Errorf("listing state = %q, want unchanged %q", got, state)
			}
		})
	}
}

// A request that is no longer pending cannot be declined (again).
func TestDeclineRequest_NotPendingRejected(t *testing.T) {
	ctx, _, listingID := setupBorrowListing(t)
	first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)
	if _, err := DeclineRequest(userCtx(ctx, testUserID), newDeclineRequest(listingID, first.ID)); err != nil {
		t.Fatalf("first DeclineRequest() error: %v", err)
	}

	_, err := DeclineRequest(userCtx(ctx, testUserID), newDeclineRequest(listingID, first.ID))
	if !errors.Is(err, ErrRequestNotPending) {
		t.Errorf("expected ErrRequestNotPending, got: %v", err)
	}
}

func TestDeclineRequest_RequestNotFound(t *testing.T) {
	ctx, _, listingID := setupBorrowListing(t)
	mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)

	_, err := DeclineRequest(userCtx(ctx, testUserID), newDeclineRequest(listingID, "no-such-request"))
	if !errors.Is(err, ErrRequestNotFound) {
		t.Errorf("expected ErrRequestNotFound, got: %v", err)
	}
}

func TestDeclineRequest_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]DeclineRequestRequest{
		"missing spaceID":   {ListingID: "listing1", RequestID: "request1"},
		"missing listingID": {SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, RequestID: "request1"},
		"missing requestID": {SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ListingID: "listing1"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DeclineRequest(userCtx(ctx, testUserID), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
