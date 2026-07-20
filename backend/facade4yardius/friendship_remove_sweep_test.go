package facade4yardius

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// seedRequest inserts a raw listing request with the given status directly into
// the DB (used to put a request into a mid-lifecycle state the facade alone
// cannot reach in a test).
func seedRequest(t *testing.T, db dal.DB, ownerSpaceID coretypes.SpaceID, listingID, requestID string, requesterSpaceID coretypes.SpaceID, status dbo4yardius.ListingRequestStatus) {
	t.Helper()
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		entry := dbo4yardius.NewListingRequestEntry(ownerSpaceID, listingID, requestID)
		*entry.Data = dbo4yardius.ListingRequestDbo{
			RequesterSpaceID:  string(requesterSpaceID),
			RequesterMemberID: "seed-member",
			Status:            status,
			CreatedAt:         time.Now(),
		}
		if err := entry.Data.Validate(); err != nil {
			t.Fatalf("seed request invalid: %v", err)
		}
		return tx.Insert(ctx, entry.Record)
	}); err != nil {
		t.Fatalf("seedRequest(%s/%s): %v", listingID, requestID, err)
	}
}

// readRequest loads one listing request by key.
func readRequestInSpace(t *testing.T, db dal.DB, ownerSpaceID coretypes.SpaceID, listingID, requestID string) *dbo4yardius.ListingRequestDbo {
	t.Helper()
	entry := dbo4yardius.NewListingRequestEntry(ownerSpaceID, listingID, requestID)
	if err := db.Get(context.Background(), entry.Record); err != nil {
		t.Fatalf("failed to read request %q: %v", requestID, err)
	}
	return entry.Data
}

// TestRemoveFriendship_AutoDeclinesPendingAndRevokesVisibility proves the
// visibility-revocation AC (yardius/yardius-mvp#ac:friendship-removal-revokes-visibility):
// removing the X↔Y edge auto-declines Y's pending borrow request on X's listing,
// returns the listing to `available`, and the ex-friend no longer sees X's
// Friends-visible listing through the discovery endpoint.
func TestRemoveFriendship_AutoDeclinesPendingAndRevokesVisibility(t *testing.T) {
	ctx, db := newFriendshipTestDB(t)
	mustBefriendXY(t, ctx)

	const listingID = "lb1"
	seedListing(t, db, fsSpaceX, listingID, dbo4yardius.ListingDbo{
		AssetID:    "asset-x1",
		Type:       dbo4yardius.ListingTypeBorrow,
		State:      dbo4yardius.StateAvailable,
		Visibility: dbo4yardius.ListingVisibilityFriends,
		CreatedAt:  time.Now(),
		CreatedBy:  fsAdultA,
	})

	// Adult B of Space Y requests to borrow X's listing → pending, X→requested.
	reqResp, err := RequestToBorrow(userCtx(ctx, fsAdultB), RequestToBorrowRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceY},
		OwnerSpaceID: fsSpaceX,
		ListingID:    listingID,
	})
	if err != nil {
		t.Fatalf("RequestToBorrow() error: %v", err)
	}
	if got := readListing(t, db, fsSpaceX, listingID).State; got != dbo4yardius.StateRequested {
		t.Fatalf("precondition: listing state = %q, want requested", got)
	}
	// Before removal, B sees X's friends-visible listing via discovery.
	before, err := GetAvailableListings(userCtx(ctx, fsAdultB), GetAvailableListingsRequest{})
	if err != nil {
		t.Fatalf("GetAvailableListings() before error: %v", err)
	}
	if !containsListing(before, fsSpaceX, listingID) {
		t.Fatalf("precondition: B should see X's friends listing before removal")
	}

	// Adult A of Space X removes the friendship.
	if err = RemoveFriendship(userCtx(ctx, fsAdultA), RemoveFriendshipRequest{
		SpaceRequest:  dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		FriendSpaceID: fsSpaceY,
	}); err != nil {
		t.Fatalf("RemoveFriendship() error: %v", err)
	}

	// Edge gone.
	if edge := readFriendshipEdge(t, db, fsSpaceX, fsSpaceY); edge != nil {
		t.Errorf("friendship edge X→Y should be removed, got %+v", edge)
	}
	// Pending request auto-declined.
	if got := readRequestInSpace(t, db, fsSpaceX, listingID, reqResp.ID).Status; got != dbo4yardius.RequestStatusDeclined {
		t.Errorf("request status = %q, want declined", got)
	}
	// Listing returned to available.
	if got := readListing(t, db, fsSpaceX, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want available after removal", got)
	}
	// Visibility revoked: B no longer sees X's listing.
	after, err := GetAvailableListings(userCtx(ctx, fsAdultB), GetAvailableListingsRequest{})
	if err != nil {
		t.Fatalf("GetAvailableListings() after error: %v", err)
	}
	if containsListing(after, fsSpaceX, listingID) {
		t.Errorf("after removal, B must NOT see X's listing anymore")
	}
}

// TestRemoveFriendship_PreservesInFlightBorrow proves the in-flight-preservation
// AC (yardius/yardius-mvp#ac:removal-preserves-inflight-borrow): a borrow that
// has advanced past pending (approved / borrowed) is untouched by removal and
// stays at its state, completable through its normal lifecycle.
func TestRemoveFriendship_PreservesInFlightBorrow(t *testing.T) {
	ctx, db := newFriendshipTestDB(t)
	mustBefriendXY(t, ctx)

	const listingID = "lb2"
	seedListing(t, db, fsSpaceX, listingID, dbo4yardius.ListingDbo{
		AssetID:    "asset-x2",
		Type:       dbo4yardius.ListingTypeBorrow,
		State:      dbo4yardius.StateBorrowed, // in-flight: past approval.
		Visibility: dbo4yardius.ListingVisibilityFriends,
		CreatedAt:  time.Now(),
		CreatedBy:  fsAdultA,
	})
	const reqID = "req-approved"
	seedRequest(t, db, fsSpaceX, listingID, reqID, fsSpaceY, dbo4yardius.RequestStatusApproved)

	if err := RemoveFriendship(userCtx(ctx, fsAdultA), RemoveFriendshipRequest{
		SpaceRequest:  dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		FriendSpaceID: fsSpaceY,
	}); err != nil {
		t.Fatalf("RemoveFriendship() error: %v", err)
	}

	// Edge gone, but the in-flight borrow is untouched.
	if edge := readFriendshipEdge(t, db, fsSpaceX, fsSpaceY); edge != nil {
		t.Errorf("friendship edge should be removed, got %+v", edge)
	}
	if got := readRequestInSpace(t, db, fsSpaceX, listingID, reqID).Status; got != dbo4yardius.RequestStatusApproved {
		t.Errorf("in-flight request status = %q, want approved (untouched)", got)
	}
	if got := readListing(t, db, fsSpaceX, listingID).State; got != dbo4yardius.StateBorrowed {
		t.Errorf("in-flight listing state = %q, want borrowed (untouched)", got)
	}
}

// containsListing reports whether the discovery response includes a listing of
// the given owning space.
func containsListing(response GetAvailableListingsResponse, spaceID coretypes.SpaceID, listingID string) bool {
	for _, l := range response.Listings {
		if l.SpaceID == spaceID && l.ListingID == listingID {
			return true
		}
	}
	return false
}
