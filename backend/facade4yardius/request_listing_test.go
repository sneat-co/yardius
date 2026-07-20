package facade4yardius

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// Requester fixtures: two befriended Spaces (Y and Z) whose members request
// listings of the owning testSpaceID. (Friendship itself is enforced by the
// discovery/read layer, not by the request facade — see RequestToBorrow.)
const (
	requesterSpaceY coretypes.SpaceID = "spaceY"
	requesterUserY                    = "userY"
	requesterSpaceZ coretypes.SpaceID = "spaceZ"
	requesterUserZ                    = "userZ"
)

// setupBorrowListing seeds the owning Space (testSpaceID/testUserID), two
// requester Spaces, one active asset, and one published `borrow` listing in
// state `available`. Returns the DB and the listing ID.
func setupBorrowListing(t *testing.T) (context.Context, dal.DB, string) {
	t.Helper()
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	seedSpace(t, db, requesterSpaceY, requesterUserY)
	seedSpace(t, db, requesterSpaceZ, requesterUserZ)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityFriends)
	request := newPublishRequest(assetID)
	request.Visibility = dbo4yardius.ListingVisibilityFriends
	published := mustPublish(t, ctx, request)
	return ctx, db, published.ID
}

// newBorrowRequest builds a RequestToBorrowRequest from the given requester
// Space against the owning testSpaceID.
func newBorrowRequest(requesterSpaceID coretypes.SpaceID, listingID string) RequestToBorrowRequest {
	return RequestToBorrowRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: requesterSpaceID},
		OwnerSpaceID: testSpaceID,
		ListingID:    listingID,
	}
}

// mustRequestToBorrow requests to borrow as the given user or fails the test.
func mustRequestToBorrow(t *testing.T, ctx context.Context, userID string, requesterSpaceID coretypes.SpaceID, listingID string) RequestToBorrowResponse {
	t.Helper()
	response, err := RequestToBorrow(userCtx(ctx, userID), newBorrowRequest(requesterSpaceID, listingID))
	if err != nil {
		t.Fatalf("RequestToBorrow() error: %v", err)
	}
	return response
}

// readRequest loads a listing request straight from the DB.
func readRequest(t *testing.T, db dal.DB, listingID, requestID string) *dbo4yardius.ListingRequestDbo {
	t.Helper()
	entry := dbo4yardius.NewListingRequestEntry(testSpaceID, listingID, requestID)
	if err := db.Get(context.Background(), entry.Record); err != nil {
		t.Fatalf("failed to read request %q of listing %q: %v", requestID, listingID, err)
	}
	return entry.Data
}

// eventsOf projects a transaction log to its event types (log order).
func eventsOf(entries []*dbo4yardius.TransactionLogEntryDbo) []dbo4yardius.EventType {
	events := make([]dbo4yardius.EventType, 0, len(entries))
	for _, entry := range entries {
		events = append(events, entry.Event)
	}
	return events
}

// countEvents counts entries of one event type in a transaction log.
func countEvents(entries []*dbo4yardius.TransactionLogEntryDbo, event dbo4yardius.EventType) int {
	n := 0
	for _, entry := range entries {
		if entry.Event == event {
			n++
		}
	}
	return n
}

// The first request creates a pending request record under the listing and
// moves the listing available → requested, appending the `request` log entry.
func TestRequestToBorrow_FirstRequestMovesListingToRequested(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)

	response := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	if response.ID == "" {
		t.Fatal("RequestToBorrow() returned an empty request ID")
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateRequested {
		t.Errorf("response listing = %+v, want state requested", response.Listing)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
		t.Errorf("stored listing state = %q, want requested", got)
	}

	// The request record is persisted as a subcollection of the listing:
	// /spaces/{ownerSpaceID}/ext/yardius/listings/{listingID}/requests/{requestID}.
	stored := readRequest(t, db, listingID, response.ID)
	if stored.RequesterSpaceID != string(requesterSpaceY) {
		t.Errorf("requesterSpaceID = %q, want %q", stored.RequesterSpaceID, requesterSpaceY)
	}
	if stored.RequesterMemberID != requesterUserY {
		t.Errorf("requesterMemberID = %q, want %q", stored.RequesterMemberID, requesterUserY)
	}
	if stored.Status != dbo4yardius.RequestStatusPending {
		t.Errorf("request status = %q, want pending", stored.Status)
	}
	if stored.CreatedAt.IsZero() {
		t.Error("request createdAt was not stamped server-side (zero value)")
	}

	log := readLog(t, db, testSpaceID, listingID)
	if len(log) != 2 || log[1].Event != dbo4yardius.EventRequest {
		t.Fatalf("log events = %v, want [publish request]", eventsOf(log))
	}
	if log[1].ActingMemberSpaceID != string(requesterSpaceY) || log[1].ActingMemberID != requesterUserY {
		t.Errorf("request acting member = %s/%s, want %s/%s",
			log[1].ActingMemberSpaceID, log[1].ActingMemberID, requesterSpaceY, requesterUserY)
	}
}

// A second request from another befriended Space is accepted while the
// listing is `requested` and keeps it in `requested`.
func TestRequestToBorrow_SecondRequestKeepsRequested(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)

	first := mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	second := mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)
	if first.ID == second.ID {
		t.Errorf("second request reused request ID %q", first.ID)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
		t.Errorf("listing state = %q, want requested", got)
	}
	for _, requestID := range []string{first.ID, second.ID} {
		if got := readRequest(t, db, listingID, requestID).Status; got != dbo4yardius.RequestStatusPending {
			t.Errorf("request %q status = %q, want pending", requestID, got)
		}
	}
	log := readLog(t, db, testSpaceID, listingID)
	if got := countEvents(log, dbo4yardius.EventRequest); got != 2 {
		t.Errorf("log has %d request events, want 2", got)
	}
}

// A member of the OWNING Space cannot request the Space's own listing — even
// via another Space they are also a member of (the excluding-owner rule of
// REQ borrow-request).
func TestRequestToBorrow_OwningSpaceMemberRejected(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	// testUserID is a member of BOTH the owning Space and this extra Space.
	const dualSpaceID coretypes.SpaceID = "spaceDual"
	seedSpace(t, db, dualSpaceID, testUserID)

	_, err := RequestToBorrow(userCtx(ctx, testUserID), newBorrowRequest(dualSpaceID, listingID))
	if !errors.Is(err, ErrOwningSpaceMemberCannotRequest) {
		t.Errorf("expected ErrOwningSpaceMemberCannotRequest, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want still available", got)
	}
}

// The caller must be a member of the requester's Space they claim to act for.
func TestRequestToBorrow_NonMemberOfRequesterSpaceRejected(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)

	_, err := RequestToBorrow(userCtx(ctx, nonMemberUserID), newBorrowRequest(requesterSpaceY, listingID))
	if !errors.Is(err, facade.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want still available", got)
	}
}

// Requests are accepted only while the borrow listing is `available` or
// `requested` — once `approved` (or beyond) no further requests are accepted.
func TestRequestToBorrow_StateMatrix(t *testing.T) {
	for _, tc := range []struct {
		state       dbo4yardius.ListingState
		requestable bool
	}{
		{dbo4yardius.StateAvailable, true},
		{dbo4yardius.StateRequested, true},
		{dbo4yardius.StateApproved, false},
		{dbo4yardius.StateBorrowed, false},
		{dbo4yardius.StateReturned, false},
		{dbo4yardius.StateClosed, false},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
			seedSpace(t, db, requesterSpaceY, requesterUserY)
			const listingID = "listing1"
			seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
				AssetID:    "asset1",
				Type:       dbo4yardius.ListingTypeBorrow,
				State:      tc.state,
				Visibility: dbo4yardius.ListingVisibilityFriends,
				CreatedAt:  time.Now(),
				CreatedBy:  testUserID,
			})

			_, err := RequestToBorrow(userCtx(ctx, requesterUserY), newBorrowRequest(requesterSpaceY, listingID))
			if tc.requestable {
				if err != nil {
					t.Fatalf("expected request to be accepted, got: %v", err)
				}
				if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateRequested {
					t.Errorf("listing state = %q, want requested", got)
				}
				return
			}
			if !errors.Is(err, ErrListingNotRequestable) {
				t.Fatalf("expected ErrListingNotRequestable, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != tc.state {
				t.Errorf("listing state = %q, want unchanged %q", got, tc.state)
			}
		})
	}
}

// Request-to-borrow applies only to `borrow` listings.
func TestRequestToBorrow_GiveawayListingRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	seedSpace(t, db, requesterSpaceY, requesterUserY)
	const listingID = "listing1"
	seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
		AssetID:    "asset1",
		Type:       dbo4yardius.ListingTypeGiveaway,
		State:      dbo4yardius.StateAvailable,
		Visibility: dbo4yardius.ListingVisibilityFriends,
		CreatedAt:  time.Now(),
		CreatedBy:  testUserID,
	})

	_, err := RequestToBorrow(userCtx(ctx, requesterUserY), newBorrowRequest(requesterSpaceY, listingID))
	if !errors.Is(err, ErrListingNotBorrowType) {
		t.Errorf("expected ErrListingNotBorrowType, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want still available", got)
	}
}

func TestRequestToBorrow_ListingNotFound(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	seedSpace(t, db, requesterSpaceY, requesterUserY)

	_, err := RequestToBorrow(userCtx(ctx, requesterUserY), newBorrowRequest(requesterSpaceY, "no-such-listing"))
	if !errors.Is(err, ErrListingNotFound) {
		t.Errorf("expected ErrListingNotFound, got: %v", err)
	}
}

func TestRequestToBorrow_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]RequestToBorrowRequest{
		"missing spaceID": {
			OwnerSpaceID: testSpaceID, ListingID: "listing1"},
		"missing ownerSpaceID": {
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: requesterSpaceY}, ListingID: "listing1"},
		"missing listingID": {
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: requesterSpaceY}, OwnerSpaceID: testSpaceID},
		"own space as owner": {
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, OwnerSpaceID: testSpaceID, ListingID: "listing1"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := RequestToBorrow(userCtx(ctx, requesterUserY), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
