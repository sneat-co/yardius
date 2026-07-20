package facade4yardius

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

func cancelRequest(listingID string) CancelListingRequest {
	return CancelListingRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ListingID:    listingID,
	}
}

// Cancel closes the listing (state `closed`), appends the cancel entry to the
// append-only log without touching the publish entry, and clears the asset's
// open-listing index.
func TestCancelListing_ClosesListingAndAppendsLog(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)
	published := mustPublish(t, ctx, newPublishRequest(assetID))
	publishEntryBefore := *readLog(t, db, testSpaceID, published.ID)[0]

	response := mustCancel(t, ctx, testSpaceID, published.ID)
	if response.ID != published.ID {
		t.Errorf("response.ID = %q, want %q", response.ID, published.ID)
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateClosed {
		t.Errorf("response listing = %+v, want state closed", response.Listing)
	}
	if got := readListing(t, db, testSpaceID, published.ID).State; got != dbo4yardius.StateClosed {
		t.Errorf("stored listing state = %q, want closed", got)
	}

	log := readLog(t, db, testSpaceID, published.ID)
	if len(log) != 2 {
		t.Fatalf("transaction log has %d entries, want 2 (publish + cancel)", len(log))
	}
	if *log[0] != publishEntryBefore {
		t.Errorf("publish log entry was mutated: %+v, want %+v (the log is append-only)", log[0], publishEntryBefore)
	}
	cancelEntry := log[1]
	if cancelEntry.Event != dbo4yardius.EventCancel {
		t.Errorf("second log event = %q, want cancel", cancelEntry.Event)
	}
	if cancelEntry.At.IsZero() {
		t.Error("cancel log entry timestamp is zero")
	}
	if cancelEntry.ActingMemberSpaceID != string(testSpaceID) || cancelEntry.ActingMemberID != testUserID {
		t.Errorf("cancel acting member = %s/%s, want %s/%s",
			cancelEntry.ActingMemberSpaceID, cancelEntry.ActingMemberID, testSpaceID, testUserID)
	}

	module := readModuleEntry(t, db, testSpaceID)
	if module == nil {
		t.Fatal("yardius module entry not found")
	}
	if openID := module.OpenListingIDByAssetID[assetID]; openID != "" {
		t.Errorf("open-listing index still maps asset %q to %q after cancel", assetID, openID)
	}
}

// Cancel declines all pending requests (REQ owner-cancel): every pending
// request moves to `declined` with one decline log entry each, in the same
// transaction that closes the listing.
func TestCancelListing_DeclinesPendingRequests(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	second := mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)

	mustCancel(t, ctx, testSpaceID, listingID)

	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateClosed {
		t.Errorf("listing state = %q, want closed", got)
	}
	for _, requestID := range []string{first.ID, second.ID} {
		if got := readRequest(t, db, listingID, requestID).Status; got != dbo4yardius.RequestStatusDeclined {
			t.Errorf("request %q status = %q, want declined", requestID, got)
		}
	}
	log := readLog(t, db, testSpaceID, listingID)
	if got := countEvents(log, dbo4yardius.EventDecline); got != 2 {
		t.Errorf("log has %d decline events, want 2 (one per pending request)", got)
	}
	if got := countEvents(log, dbo4yardius.EventCancel); got != 1 {
		t.Errorf("log has %d cancel events, want 1", got)
	}
}

// Verifies: yardius/yardius-mvp#ac:persistence-layout (writes are rejected
// for non-members of the owning Space): a non-member cannot cancel.
func TestCancelListing_NonMemberRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)
	published := mustPublish(t, ctx, newPublishRequest(assetID))

	_, err := CancelListing(userCtx(ctx, nonMemberUserID), cancelRequest(published.ID))
	if !errors.Is(err, facade.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, published.ID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want still available", got)
	}
}

func TestCancelListing_NotFound(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)

	_, err := CancelListing(userCtx(ctx, testUserID), cancelRequest("no-such-listing"))
	if !errors.Is(err, ErrListingNotFound) {
		t.Errorf("expected ErrListingNotFound, got: %v", err)
	}
}

func TestCancelListing_AlreadyClosedRejected(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)
	published := mustPublish(t, ctx, newPublishRequest(assetID))
	mustCancel(t, ctx, testSpaceID, published.ID)

	_, err := CancelListing(userCtx(ctx, testUserID), cancelRequest(published.ID))
	if !errors.Is(err, ErrListingNotOpen) {
		t.Errorf("expected ErrListingNotOpen, got: %v", err)
	}
}

// Cancel is allowed while the listing is open and BEFORE borrowed/transferred
// (REQ owner-cancel). Mid-lifecycle states are seeded raw so each case tests
// exactly one state without walking the whole lifecycle.
func TestCancelListing_StateMatrix(t *testing.T) {
	for _, tc := range []struct {
		listingType dbo4yardius.ListingType
		state       dbo4yardius.ListingState
		cancellable bool
	}{
		{dbo4yardius.ListingTypeBorrow, dbo4yardius.StateAvailable, true},
		{dbo4yardius.ListingTypeBorrow, dbo4yardius.StateRequested, true},
		{dbo4yardius.ListingTypeBorrow, dbo4yardius.StateApproved, true},
		{dbo4yardius.ListingTypeBorrow, dbo4yardius.StateBorrowed, false},
		{dbo4yardius.ListingTypeBorrow, dbo4yardius.StateReturned, false},
		{dbo4yardius.ListingTypeGiveaway, dbo4yardius.StateAvailable, true},
		{dbo4yardius.ListingTypeGiveaway, dbo4yardius.StateClaimed, true},
		{dbo4yardius.ListingTypeGiveaway, dbo4yardius.StateTransferred, false},
	} {
		t.Run(fmt.Sprintf("%s %s", tc.listingType, tc.state), func(t *testing.T) {
			ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
			const listingID = "listing1"
			seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
				AssetID:    "asset1",
				Type:       tc.listingType,
				State:      tc.state,
				Visibility: dbo4yardius.ListingVisibilityMembers,
				CreatedAt:  time.Now(),
				CreatedBy:  testUserID,
			})

			_, err := CancelListing(userCtx(ctx, testUserID), cancelRequest(listingID))
			if tc.cancellable {
				if err != nil {
					t.Fatalf("expected cancel to succeed, got: %v", err)
				}
				if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateClosed {
					t.Errorf("listing state = %q, want closed", got)
				}
				return
			}
			if !errors.Is(err, ErrListingNotCancellable) {
				t.Fatalf("expected ErrListingNotCancellable, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != tc.state {
				t.Errorf("listing state = %q, want unchanged %q", got, tc.state)
			}
		})
	}
}

func TestCancelListing_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]CancelListingRequest{
		"missing spaceID":   {ListingID: "listing1"},
		"missing listingID": {SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := CancelListing(userCtx(ctx, testUserID), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
