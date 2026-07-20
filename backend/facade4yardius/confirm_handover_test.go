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

// newConfirmHandoverRequest builds a ConfirmHandoverRequest for the owning
// testSpaceID.
func newConfirmHandoverRequest(listingID string) ConfirmHandoverRequest {
	return ConfirmHandoverRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ListingID:    listingID,
	}
}

// mustConfirmHandover confirms handover as testUserID or fails the test.
func mustConfirmHandover(t *testing.T, ctx context.Context, listingID string) ConfirmHandoverResponse {
	t.Helper()
	response, err := ConfirmHandover(userCtx(ctx, testUserID), newConfirmHandoverRequest(listingID))
	if err != nil {
		t.Fatalf("ConfirmHandover() error: %v", err)
	}
	return response
}

// setupApprovedBorrowListing seeds the owning Space, one requester Space, one
// published `borrow` listing, one request from the requester, and approves
// it — leaving the listing in state `approved` with exactly one approved
// request. Returns the DB, the listing ID, and the approved request ID.
func setupApprovedBorrowListing(t *testing.T) (ctx context.Context, db dal.DB, listingID, requestID string) {
	t.Helper()
	ctx, db, listingID = setupBorrowListing(t)
	requested := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	if _, err := ApproveRequest(userCtx(ctx, testUserID), newApproveRequest(listingID, requested.ID)); err != nil {
		t.Fatalf("ApproveRequest() error: %v", err)
	}
	return ctx, db, listingID, requested.ID
}

// Verifies: yardius/yardius-mvp#ac:transaction-log-append-only (the
// `handover` leg of the borrow machine). ConfirmHandover moves an approved
// listing to `borrowed` and appends exactly one `handover` log entry with the
// approving owner as the acting member.
func TestConfirmHandover_MovesApprovedToBorrowed(t *testing.T) {
	ctx, db, listingID, _ := setupApprovedBorrowListing(t)
	logBefore := readLog(t, db, testSpaceID, listingID)

	response := mustConfirmHandover(t, ctx, listingID)
	if response.ID != listingID {
		t.Errorf("response.ID = %q, want %q", response.ID, listingID)
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateBorrowed {
		t.Errorf("response listing = %+v, want state borrowed", response.Listing)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateBorrowed {
		t.Errorf("stored listing state = %q, want borrowed", got)
	}

	log := readLog(t, db, testSpaceID, listingID)
	if len(log) != len(logBefore)+1 {
		t.Fatalf("log has %d entries, want %d (one new handover entry)", len(log), len(logBefore)+1)
	}
	handoverEntry := log[len(log)-1]
	if handoverEntry.Event != dbo4yardius.EventHandover {
		t.Errorf("new log event = %q, want handover", handoverEntry.Event)
	}
	if handoverEntry.At.IsZero() {
		t.Error("handover log entry timestamp is zero")
	}
	if handoverEntry.ActingMemberSpaceID != string(testSpaceID) || handoverEntry.ActingMemberID != testUserID {
		t.Errorf("handover acting member = %s/%s, want %s/%s",
			handoverEntry.ActingMemberSpaceID, handoverEntry.ActingMemberID, testSpaceID, testUserID)
	}
}

// Verifies: yardius/yardius-mvp#ac:non-owner-cannot-drive-lifecycle.
// ConfirmHandover is owner-only: the approved requester, another requester,
// and a total stranger are all rejected as unauthorized with the listing
// state unchanged.
func TestConfirmHandover_OwnerOnlyMatrix(t *testing.T) {
	for _, actorUserID := range []string{requesterUserY, requesterUserZ, nonMemberUserID} {
		t.Run("actor "+actorUserID, func(t *testing.T) {
			ctx, db, listingID, _ := setupApprovedBorrowListing(t)

			_, err := ConfirmHandover(userCtx(ctx, actorUserID), newConfirmHandoverRequest(listingID))
			if !errors.Is(err, facade.ErrUnauthorized) {
				t.Errorf("expected ErrUnauthorized, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateApproved {
				t.Errorf("listing state = %q, want unchanged approved", got)
			}
		})
	}
}

// ConfirmHandover is legal only while the listing is `approved`.
func TestConfirmHandover_ListingStateMatrix(t *testing.T) {
	for _, state := range []dbo4yardius.ListingState{
		dbo4yardius.StateAvailable,
		dbo4yardius.StateRequested,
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
				Visibility: dbo4yardius.ListingVisibilityMembers,
				CreatedAt:  time.Now(),
				CreatedBy:  testUserID,
			})

			_, err := ConfirmHandover(userCtx(ctx, testUserID), newConfirmHandoverRequest(listingID))
			if !errors.Is(err, ErrListingNotAwaitingHandover) {
				t.Fatalf("expected ErrListingNotAwaitingHandover, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != state {
				t.Errorf("listing state = %q, want unchanged %q", got, state)
			}
		})
	}
}

// ConfirmHandover applies only to `borrow` listings.
func TestConfirmHandover_GiveawayListingRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	const listingID = "listing1"
	seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
		AssetID:    "asset1",
		Type:       dbo4yardius.ListingTypeGiveaway,
		State:      dbo4yardius.StateClaimed,
		Visibility: dbo4yardius.ListingVisibilityMembers,
		CreatedAt:  time.Now(),
		CreatedBy:  testUserID,
	})

	_, err := ConfirmHandover(userCtx(ctx, testUserID), newConfirmHandoverRequest(listingID))
	if !errors.Is(err, ErrListingNotBorrowType) {
		t.Errorf("expected ErrListingNotBorrowType, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateClaimed {
		t.Errorf("listing state = %q, want still claimed", got)
	}
}

func TestConfirmHandover_NotFound(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)

	_, err := ConfirmHandover(userCtx(ctx, testUserID), newConfirmHandoverRequest("no-such-listing"))
	if !errors.Is(err, ErrListingNotFound) {
		t.Errorf("expected ErrListingNotFound, got: %v", err)
	}
}

func TestConfirmHandover_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]ConfirmHandoverRequest{
		"missing spaceID":   {ListingID: "listing1"},
		"missing listingID": {SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ConfirmHandover(userCtx(ctx, testUserID), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
