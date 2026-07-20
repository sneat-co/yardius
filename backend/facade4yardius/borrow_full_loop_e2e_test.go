package facade4yardius

import (
	"testing"
	"time"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// TestBorrowFullLoop_E2E exercises the whole borrow lifecycle end-to-end
// between two befriended family Spaces through the real facade
// (yardius/yardius-mvp#ac:borrow-full-loop):
//
//	X publishes a borrow listing → B (of befriended Y) requests → A (of X)
//	approves → A confirms handover → A confirms return.
//
// It asserts the state progression Available → Requested → Approved → Borrowed
// → Closed, that the discovery endpoint shows the listing to the borrower while
// it is open, that the append-only transaction log accumulates
// request/approve/handover/return in order, and that the asset is republishable
// once the loop closes (its single-open-listing index entry is cleared).
func TestBorrowFullLoop_E2E(t *testing.T) {
	ctx, db := newFriendshipTestDB(t)
	mustBefriendXY(t, ctx)
	assertState := func(want dbo4yardius.ListingState) {
		t.Helper()
		if got := readListing(t, db, fsSpaceX, "loop1").State; got != want {
			t.Fatalf("listing state = %q, want %q", got, want)
		}
	}

	const listingID = "loop1"
	const assetID = "asset-loop"
	seedListing(t, db, fsSpaceX, listingID, dbo4yardius.ListingDbo{
		AssetID:    assetID,
		Type:       dbo4yardius.ListingTypeBorrow,
		State:      dbo4yardius.StateAvailable,
		Visibility: dbo4yardius.ListingVisibilityFriends,
		CreatedAt:  time.Now(),
		CreatedBy:  fsAdultA,
	})

	// Discovery: borrower B (member of the befriended Space Y) sees X's listing.
	discovery, err := GetAvailableListings(userCtx(ctx, fsAdultB), GetAvailableListingsRequest{})
	if err != nil {
		t.Fatalf("GetAvailableListings() error: %v", err)
	}
	if !containsListing(discovery, fsSpaceX, listingID) {
		t.Fatalf("borrower should discover X's friends listing")
	}

	// 1. B requests to borrow → Requested.
	reqResp, err := RequestToBorrow(userCtx(ctx, fsAdultB), RequestToBorrowRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceY},
		OwnerSpaceID: fsSpaceX,
		ListingID:    listingID,
	})
	if err != nil {
		t.Fatalf("RequestToBorrow() error: %v", err)
	}
	assertState(dbo4yardius.StateRequested)

	// 2. A approves the request → Approved.
	if _, err = ApproveRequest(userCtx(ctx, fsAdultA), ApproveRequestRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		ListingID:    listingID,
		RequestID:    reqResp.ID,
	}); err != nil {
		t.Fatalf("ApproveRequest() error: %v", err)
	}
	assertState(dbo4yardius.StateApproved)

	// 3. A confirms handover → Borrowed.
	if _, err = ConfirmHandover(userCtx(ctx, fsAdultA), ConfirmHandoverRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		ListingID:    listingID,
	}); err != nil {
		t.Fatalf("ConfirmHandover() error: %v", err)
	}
	assertState(dbo4yardius.StateBorrowed)

	// 4. A confirms return → Closed (via the unobserved returned auto-close hop).
	if _, err = ConfirmReturn(userCtx(ctx, fsAdultA), ConfirmReturnRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		ListingID:    listingID,
	}); err != nil {
		t.Fatalf("ConfirmReturn() error: %v", err)
	}
	assertState(dbo4yardius.StateClosed)

	// The append-only log accumulated the whole loop in order.
	wantEvents := []dbo4yardius.EventType{
		dbo4yardius.EventRequest,
		dbo4yardius.EventApprove,
		dbo4yardius.EventHandover,
		dbo4yardius.EventReturn,
	}
	log := readLog(t, db, fsSpaceX, listingID)
	if len(log) != len(wantEvents) {
		t.Fatalf("transaction log has %d entries, want %d: %+v", len(log), len(wantEvents), log)
	}
	for i, want := range wantEvents {
		if log[i].Event != want {
			t.Errorf("log[%d] event = %q, want %q", i, log[i].Event, want)
		}
	}

	// The asset is republishable: the single-open-listing index entry is cleared.
	module := readModuleEntry(t, db, fsSpaceX)
	if module != nil {
		if _, stillOpen := module.OpenListingIDByAssetID[assetID]; stillOpen {
			t.Errorf("asset %q should be republishable after close, but its open-listing index entry remains", assetID)
		}
	}

	// Discovery no longer surfaces the closed listing.
	after, err := GetAvailableListings(userCtx(ctx, fsAdultB), GetAvailableListingsRequest{})
	if err != nil {
		t.Fatalf("GetAvailableListings() after close error: %v", err)
	}
	if containsListing(after, fsSpaceX, listingID) {
		t.Errorf("a closed listing must not appear in discovery")
	}
}
