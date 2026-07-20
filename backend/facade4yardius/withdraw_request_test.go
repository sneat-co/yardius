package facade4yardius

import (
	"errors"
	"testing"

	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// newWithdrawRequest builds a WithdrawRequestRequest from the given requester
// Space against the owning testSpaceID.
func newWithdrawRequest(requesterSpaceID coretypes.SpaceID, listingID, requestID string) WithdrawRequestRequest {
	return WithdrawRequestRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: requesterSpaceID},
		OwnerSpaceID: testSpaceID,
		ListingID:    listingID,
		RequestID:    requestID,
	}
}

// Verifies: yardius/yardius-mvp#ac:requester-withdraws. Withdrawing the only
// pending request removes it from the pending list (status `withdrawn`), logs
// the withdrawal, and returns the listing to `available`.
func TestWithdrawRequest_LastPendingReturnsListingToAvailable(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	requested := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)

	response, err := WithdrawRequest(userCtx(ctx, requesterUserY), newWithdrawRequest(requesterSpaceY, listingID, requested.ID))
	if err != nil {
		t.Fatalf("WithdrawRequest() error: %v", err)
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateAvailable {
		t.Errorf("response listing = %+v, want state available", response.Listing)
	}
	// The request left the pending list but stays persisted for audit.
	if got := readRequest(t, db, listingID, requested.ID).Status; got != dbo4yardius.RequestStatusWithdrawn {
		t.Errorf("request status = %q, want withdrawn", got)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want available", got)
	}

	// The withdrawal is logged as a requester-side event.
	log := readLog(t, db, testSpaceID, listingID)
	if got := eventsOf(log); len(got) != 3 || got[2] != dbo4yardius.EventWithdraw {
		t.Fatalf("log events = %v, want [publish request withdraw]", got)
	}
	if log[2].ActingMemberSpaceID != string(requesterSpaceY) || log[2].ActingMemberID != requesterUserY {
		t.Errorf("withdraw acting member = %s/%s, want %s/%s",
			log[2].ActingMemberSpaceID, log[2].ActingMemberID, requesterSpaceY, requesterUserY)
	}
}

// While another request is still pending, withdrawing one keeps the listing
// in `requested`.
func TestWithdrawRequest_KeepsRequestedWhileOthersPending(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	second := mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)

	if _, err := WithdrawRequest(userCtx(ctx, requesterUserY), newWithdrawRequest(requesterSpaceY, listingID, first.ID)); err != nil {
		t.Fatalf("WithdrawRequest() error: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
		t.Errorf("listing state = %q, want still requested", got)
	}
	if got := readRequest(t, db, listingID, second.ID).Status; got != dbo4yardius.RequestStatusPending {
		t.Errorf("other request status = %q, want still pending", got)
	}
}

// Only the requester may withdraw their own pending request: another member
// path, a different requester, and a non-member are all rejected with the
// listing state and the request status unchanged.
func TestWithdrawRequest_OnlyRequesterMayWithdraw(t *testing.T) {
	for _, tc := range []struct {
		name        string
		actorUserID string
		actorSpace  coretypes.SpaceID
		wantErr     error
	}{
		{name: "another member of the requester's space", actorUserID: "userY2", actorSpace: requesterSpaceY, wantErr: ErrNotRequestOwner},
		{name: "a different requester via their own space", actorUserID: requesterUserZ, actorSpace: requesterSpaceZ, wantErr: ErrNotRequestOwner},
		{name: "owning-space member via the owner space", actorUserID: testUserID, actorSpace: testSpaceID, wantErr: ErrNotRequestOwner},
		{name: "non-member of the claimed space", actorUserID: nonMemberUserID, actorSpace: requesterSpaceY, wantErr: facade.ErrUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
			seedSpace(t, db, requesterSpaceY, requesterUserY, "userY2")
			seedSpace(t, db, requesterSpaceZ, requesterUserZ)
			assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)
			published := mustPublish(t, ctx, newPublishRequest(assetID))
			requested := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, published.ID)

			_, err := WithdrawRequest(userCtx(ctx, tc.actorUserID), newWithdrawRequest(tc.actorSpace, published.ID, requested.ID))
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("expected %v, got: %v", tc.wantErr, err)
			}
			if got := readListing(t, db, testSpaceID, published.ID).State; got != dbo4yardius.StateRequested {
				t.Errorf("listing state = %q, want unchanged requested", got)
			}
			if got := readRequest(t, db, published.ID, requested.ID).Status; got != dbo4yardius.RequestStatusPending {
				t.Errorf("request status = %q, want unchanged pending", got)
			}
		})
	}
}

// A request that is no longer pending cannot be withdrawn again.
func TestWithdrawRequest_NotPendingRejected(t *testing.T) {
	ctx, _, listingID := setupBorrowListing(t)
	requested := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	if _, err := WithdrawRequest(userCtx(ctx, requesterUserY), newWithdrawRequest(requesterSpaceY, listingID, requested.ID)); err != nil {
		t.Fatalf("first WithdrawRequest() error: %v", err)
	}

	_, err := WithdrawRequest(userCtx(ctx, requesterUserY), newWithdrawRequest(requesterSpaceY, listingID, requested.ID))
	if !errors.Is(err, ErrRequestNotPending) {
		t.Errorf("expected ErrRequestNotPending, got: %v", err)
	}
}

func TestWithdrawRequest_RequestNotFound(t *testing.T) {
	ctx, _, listingID := setupBorrowListing(t)

	_, err := WithdrawRequest(userCtx(ctx, requesterUserY), newWithdrawRequest(requesterSpaceY, listingID, "no-such-request"))
	if !errors.Is(err, ErrRequestNotFound) {
		t.Errorf("expected ErrRequestNotFound, got: %v", err)
	}
}

func TestWithdrawRequest_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]WithdrawRequestRequest{
		"missing spaceID": {
			OwnerSpaceID: testSpaceID, ListingID: "listing1", RequestID: "request1"},
		"missing ownerSpaceID": {
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: requesterSpaceY}, ListingID: "listing1", RequestID: "request1"},
		"missing listingID": {
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: requesterSpaceY}, OwnerSpaceID: testSpaceID, RequestID: "request1"},
		"missing requestID": {
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: requesterSpaceY}, OwnerSpaceID: testSpaceID, ListingID: "listing1"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := WithdrawRequest(userCtx(ctx, requesterUserY), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
