package facade4yardius

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// newConfirmReturnRequest builds a ConfirmReturnRequest for the owning
// testSpaceID.
func newConfirmReturnRequest(listingID string) ConfirmReturnRequest {
	return ConfirmReturnRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ListingID:    listingID,
	}
}

// setupBorrowedListing seeds an approved borrow listing (setupApprovedBorrowListing)
// and confirms handover, leaving the listing in state `borrowed`. Returns the
// DB, the listing ID, and the asset ID.
func setupBorrowedListing(t *testing.T) (ctx context.Context, db dal.DB, listingID, assetID string) {
	t.Helper()
	ctx, db, listingID, _ = setupApprovedBorrowListing(t)
	assetID = readListing(t, db, testSpaceID, listingID).AssetID
	mustConfirmHandover(t, ctx, listingID)
	return ctx, db, listingID, assetID
}

// Verifies: yardius/yardius-mvp#ac:transaction-log-append-only (the `return`
// leg of the borrow machine). ConfirmReturn closes a borrowed listing,
// appends exactly one `return` log entry (borrowed → returned → closed is
// recorded as a single event — see ConfirmReturn's doc comment), and clears
// the asset's open-listing index so it can be published again.
func TestConfirmReturn_ClosesListingAndAppendsLog(t *testing.T) {
	ctx, db, listingID, assetID := setupBorrowedListing(t)
	logBefore := readLog(t, db, testSpaceID, listingID)

	response := mustConfirmReturn(t, ctx, listingID)
	if response.ID != listingID {
		t.Errorf("response.ID = %q, want %q", response.ID, listingID)
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateClosed {
		t.Errorf("response listing = %+v, want state closed", response.Listing)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateClosed {
		t.Errorf("stored listing state = %q, want closed", got)
	}

	log := readLog(t, db, testSpaceID, listingID)
	if len(log) != len(logBefore)+1 {
		t.Fatalf("log has %d entries, want %d (one new return entry)", len(log), len(logBefore)+1)
	}
	returnEntry := log[len(log)-1]
	if returnEntry.Event != dbo4yardius.EventReturn {
		t.Errorf("new log event = %q, want return", returnEntry.Event)
	}
	if returnEntry.At.IsZero() {
		t.Error("return log entry timestamp is zero")
	}
	if returnEntry.ActingMemberSpaceID != string(testSpaceID) || returnEntry.ActingMemberID != testUserID {
		t.Errorf("return acting member = %s/%s, want %s/%s",
			returnEntry.ActingMemberSpaceID, returnEntry.ActingMemberID, testSpaceID, testUserID)
	}

	module := readModuleEntry(t, db, testSpaceID)
	if module == nil {
		t.Fatal("yardius module entry not found")
	}
	if openID := module.OpenListingIDByAssetID[assetID]; openID != "" {
		t.Errorf("open-listing index still maps asset %q to %q after return", assetID, openID)
	}
}

// The asset can be published again once its listing is closed via return —
// the same republishable-after-close guarantee CancelListing provides.
func TestConfirmReturn_AssetRepublishableAfterReturn(t *testing.T) {
	ctx, db, listingID, assetID := setupBorrowedListing(t)
	mustConfirmReturn(t, ctx, listingID)

	republished, err := PublishListing(userCtx(ctx, testUserID), newPublishRequest(assetID))
	if err != nil {
		t.Fatalf("PublishListing() after return error: %v", err)
	}
	if republished.ID == listingID {
		t.Errorf("republished listing reused the closed listing's ID %q", listingID)
	}
	if got := readListing(t, db, testSpaceID, republished.ID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("republished listing state = %q, want available", got)
	}
}

// Verifies: yardius/yardius-mvp#ac:non-owner-cannot-drive-lifecycle.
// ConfirmReturn is owner-only: the borrower, another requester, and a total
// stranger are all rejected as unauthorized with the listing state
// unchanged.
func TestConfirmReturn_OwnerOnlyMatrix(t *testing.T) {
	for _, actorUserID := range []string{requesterUserY, requesterUserZ, nonMemberUserID} {
		t.Run("actor "+actorUserID, func(t *testing.T) {
			ctx, db, listingID, _ := setupBorrowedListing(t)

			_, err := ConfirmReturn(userCtx(ctx, actorUserID), newConfirmReturnRequest(listingID))
			if !errors.Is(err, facade.ErrUnauthorized) {
				t.Errorf("expected ErrUnauthorized, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateBorrowed {
				t.Errorf("listing state = %q, want unchanged borrowed", got)
			}
		})
	}
}

// ConfirmReturn is legal only while the listing is `borrowed`.
func TestConfirmReturn_ListingStateMatrix(t *testing.T) {
	for _, state := range []dbo4yardius.ListingState{
		dbo4yardius.StateAvailable,
		dbo4yardius.StateRequested,
		dbo4yardius.StateApproved,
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
				Visibility: dbo4yardius.ListingVisibilityMembers,
				CreatedAt:  time.Now(),
				CreatedBy:  testUserID,
			})

			_, err := ConfirmReturn(userCtx(ctx, testUserID), newConfirmReturnRequest(listingID))
			if !errors.Is(err, ErrListingNotAwaitingReturn) {
				t.Fatalf("expected ErrListingNotAwaitingReturn, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != state {
				t.Errorf("listing state = %q, want unchanged %q", got, state)
			}
		})
	}
}

// ConfirmReturn applies only to `borrow` listings.
func TestConfirmReturn_GiveawayListingRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	const listingID = "listing1"
	seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
		AssetID:    "asset1",
		Type:       dbo4yardius.ListingTypeGiveaway,
		State:      dbo4yardius.StateTransferred,
		Visibility: dbo4yardius.ListingVisibilityMembers,
		CreatedAt:  time.Now(),
		CreatedBy:  testUserID,
	})

	_, err := ConfirmReturn(userCtx(ctx, testUserID), newConfirmReturnRequest(listingID))
	if !errors.Is(err, ErrListingNotBorrowType) {
		t.Errorf("expected ErrListingNotBorrowType, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateTransferred {
		t.Errorf("listing state = %q, want still transferred", got)
	}
}

func TestConfirmReturn_NotFound(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)

	_, err := ConfirmReturn(userCtx(ctx, testUserID), newConfirmReturnRequest("no-such-listing"))
	if !errors.Is(err, ErrListingNotFound) {
		t.Errorf("expected ErrListingNotFound, got: %v", err)
	}
}

func TestConfirmReturn_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]ConfirmReturnRequest{
		"missing spaceID":   {ListingID: "listing1"},
		"missing listingID": {SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ConfirmReturn(userCtx(ctx, testUserID), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}

// mustConfirmReturn confirms return as testUserID or fails the test.
func mustConfirmReturn(t *testing.T, ctx context.Context, listingID string) ConfirmReturnResponse {
	t.Helper()
	response, err := ConfirmReturn(userCtx(ctx, testUserID), newConfirmReturnRequest(listingID))
	if err != nil {
		t.Fatalf("ConfirmReturn() error: %v", err)
	}
	return response
}
