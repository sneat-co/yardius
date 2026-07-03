package facade4yardius

import (
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// newGiveawayPublishRequest builds a fully-populated PublishListingRequest
// for a `giveaway` listing (newPublishRequest, from helpers_test.go, always
// publishes `borrow`).
func newGiveawayPublishRequest(assetID string) PublishListingRequest {
	request := newPublishRequest(assetID)
	request.Type = dbo4yardius.ListingTypeGiveaway
	return request
}

// setupGiveawayListing seeds the owning Space (testSpaceID/testUserID), two
// claimant Spaces, one active asset, and one published `giveaway` listing in
// state `available`. Returns the DB and the listing ID.
func setupGiveawayListing(t *testing.T) (dbID string, listingID string) {
	t.Helper()
	db := newTestDBWithSpace(t, testSpaceID, testUserID)
	seedSpace(t, db, requesterSpaceY, requesterUserY)
	seedSpace(t, db, requesterSpaceZ, requesterUserZ)
	assetID := seedAsset(t, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityFriends)
	request := newGiveawayPublishRequest(assetID)
	request.Visibility = dbo4yardius.ListingVisibilityFriends
	published := mustPublish(t, request)
	_ = dbID
	return "", published.ID
}

// newClaimRequest builds a ClaimListingRequest from the given claimant Space
// against the owning testSpaceID.
func newClaimRequest(claimantSpaceID coretypes.SpaceID, listingID string) ClaimListingRequest {
	return ClaimListingRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: claimantSpaceID},
		OwnerSpaceID: testSpaceID,
		ListingID:    listingID,
	}
}

// mustClaimListing claims as the given user or fails the test.
func mustClaimListing(t *testing.T, userID string, claimantSpaceID coretypes.SpaceID, listingID string) ClaimListingResponse {
	t.Helper()
	response, err := ClaimListing(userCtx(userID), newClaimRequest(claimantSpaceID, listingID))
	if err != nil {
		t.Fatalf("ClaimListing() error: %v", err)
	}
	return response
}

// The first claim creates a pending claim record under the listing and
// appends the `claim` log entry. Unlike RequestToBorrow, a claim does NOT
// move the listing off `available` — give-away claims accumulate while the
// listing stays `available` (no separate "requested" resting state in
// dbo4yardius.GiveawayStates).
func TestClaimListing_ClaimKeepsListingAvailable(t *testing.T) {
	_, listingID := setupGiveawayListing(t)
	db := facade.GetSneatDB
	_ = db

	response := mustClaimListing(t, requesterUserY, requesterSpaceY, listingID)
	if response.ID == "" {
		t.Fatal("ClaimListing() returned an empty claim ID")
	}
	if response.Listing == nil || response.Listing.State != dbo4yardius.StateAvailable {
		t.Errorf("response listing = %+v, want state available", response.Listing)
	}

	stored := readClaim(t, listingID, response.ID)
	if stored.RequesterSpaceID != string(requesterSpaceY) {
		t.Errorf("requesterSpaceID = %q, want %q", stored.RequesterSpaceID, requesterSpaceY)
	}
	if stored.RequesterMemberID != requesterUserY {
		t.Errorf("requesterMemberID = %q, want %q", stored.RequesterMemberID, requesterUserY)
	}
	if stored.Status != dbo4yardius.RequestStatusPending {
		t.Errorf("claim status = %q, want pending", stored.Status)
	}
	if stored.CreatedAt.IsZero() {
		t.Error("claim createdAt was not stamped server-side (zero value)")
	}

	log := readClaimLog(t, listingID)
	if len(log) != 2 || log[1].Event != dbo4yardius.EventClaim {
		t.Fatalf("log events = %v, want [publish claim]", eventsOf(log))
	}
	if log[1].ActingMemberSpaceID != string(requesterSpaceY) || log[1].ActingMemberID != requesterUserY {
		t.Errorf("claim acting member = %s/%s, want %s/%s",
			log[1].ActingMemberSpaceID, log[1].ActingMemberID, requesterSpaceY, requesterUserY)
	}
}

// Multiple claims from different befriended Spaces accumulate while the
// listing stays `available`.
func TestClaimListing_MultipleClaimsAccumulateWhileAvailable(t *testing.T) {
	_, listingID := setupGiveawayListing(t)

	first := mustClaimListing(t, requesterUserY, requesterSpaceY, listingID)
	second := mustClaimListing(t, requesterUserZ, requesterSpaceZ, listingID)
	if first.ID == second.ID {
		t.Errorf("second claim reused claim ID %q", first.ID)
	}
	if second.Listing == nil || second.Listing.State != dbo4yardius.StateAvailable {
		t.Errorf("listing state after second claim = %+v, want available", second.Listing)
	}
	for _, claimID := range []string{first.ID, second.ID} {
		if got := readClaim(t, listingID, claimID).Status; got != dbo4yardius.RequestStatusPending {
			t.Errorf("claim %q status = %q, want pending", claimID, got)
		}
	}
	log := readClaimLog(t, listingID)
	if got := countEvents(log, dbo4yardius.EventClaim); got != 2 {
		t.Errorf("log has %d claim events, want 2", got)
	}
}

// A member of the OWNING Space cannot claim the Space's own listing — even
// via another Space they are also a member of (mirrors
// TestRequestToBorrow_OwningSpaceMemberRejected).
func TestClaimListing_OwningSpaceMemberRejected(t *testing.T) {
	_, listingID := setupGiveawayListing(t)
	const dualSpaceID coretypes.SpaceID = "spaceDual"
	db, err := facade.GetSneatDB(userCtx(testUserID))
	if err != nil {
		t.Fatalf("failed to get db: %v", err)
	}
	seedSpace(t, db, dualSpaceID, testUserID)

	_, err = ClaimListing(userCtx(testUserID), newClaimRequest(dualSpaceID, listingID))
	if !errors.Is(err, ErrOwningSpaceMemberCannotClaim) {
		t.Errorf("expected ErrOwningSpaceMemberCannotClaim, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want still available", got)
	}
}

// The caller must be a member of the claimant's Space they claim to act for.
func TestClaimListing_NonMemberOfClaimantSpaceRejected(t *testing.T) {
	_, listingID := setupGiveawayListing(t)
	db, err := facade.GetSneatDB(userCtx(nonMemberUserID))
	if err != nil {
		t.Fatalf("failed to get db: %v", err)
	}

	_, err = ClaimListing(userCtx(nonMemberUserID), newClaimRequest(requesterSpaceY, listingID))
	if !errors.Is(err, facade.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want still available", got)
	}
}

// Claims are accepted only while the give-away listing is `available` —
// unlike borrow (available OR requested), give-away has no second
// accumulating state.
func TestClaimListing_StateMatrix(t *testing.T) {
	for _, tc := range []struct {
		state     dbo4yardius.ListingState
		claimable bool
	}{
		{dbo4yardius.StateAvailable, true},
		{dbo4yardius.StateClaimed, false},
		{dbo4yardius.StateTransferred, false},
		{dbo4yardius.StateClosed, false},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			db := newTestDBWithSpace(t, testSpaceID, testUserID)
			seedSpace(t, db, requesterSpaceY, requesterUserY)
			const listingID = "listing1"
			seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
				AssetID:    "asset1",
				Type:       dbo4yardius.ListingTypeGiveaway,
				State:      tc.state,
				Visibility: dbo4yardius.ListingVisibilityFriends,
				CreatedAt:  time.Now(),
				CreatedBy:  testUserID,
			})

			_, err := ClaimListing(userCtx(requesterUserY), newClaimRequest(requesterSpaceY, listingID))
			if tc.claimable {
				if err != nil {
					t.Fatalf("expected claim to be accepted, got: %v", err)
				}
				if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
					t.Errorf("listing state = %q, want still available", got)
				}
				return
			}
			if !errors.Is(err, ErrListingNotClaimable) {
				t.Fatalf("expected ErrListingNotClaimable, got: %v", err)
			}
			if got := readListing(t, db, testSpaceID, listingID).State; got != tc.state {
				t.Errorf("listing state = %q, want unchanged %q", got, tc.state)
			}
		})
	}
}

// ClaimListing applies only to `giveaway` listings.
func TestClaimListing_BorrowListingRejected(t *testing.T) {
	db := newTestDBWithSpace(t, testSpaceID, testUserID)
	seedSpace(t, db, requesterSpaceY, requesterUserY)
	const listingID = "listing1"
	seedListing(t, db, testSpaceID, listingID, dbo4yardius.ListingDbo{
		AssetID:    "asset1",
		Type:       dbo4yardius.ListingTypeBorrow,
		State:      dbo4yardius.StateAvailable,
		Visibility: dbo4yardius.ListingVisibilityFriends,
		CreatedAt:  time.Now(),
		CreatedBy:  testUserID,
	})

	_, err := ClaimListing(userCtx(requesterUserY), newClaimRequest(requesterSpaceY, listingID))
	if !errors.Is(err, ErrListingNotGiveawayType) {
		t.Errorf("expected ErrListingNotGiveawayType, got: %v", err)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("listing state = %q, want still available", got)
	}
}

func TestClaimListing_ListingNotFound(t *testing.T) {
	db := newTestDBWithSpace(t, testSpaceID, testUserID)
	seedSpace(t, db, requesterSpaceY, requesterUserY)

	_, err := ClaimListing(userCtx(requesterUserY), newClaimRequest(requesterSpaceY, "no-such-listing"))
	if !errors.Is(err, ErrListingNotFound) {
		t.Errorf("expected ErrListingNotFound, got: %v", err)
	}
}

func TestClaimListing_ValidatesRequest(t *testing.T) {
	newTestDBWithSpace(t, testSpaceID, testUserID)
	for name, request := range map[string]ClaimListingRequest{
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
			if _, err := ClaimListing(userCtx(requesterUserY), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}

// readClaim loads a listing claim straight from the DB by its dalgo key
// (claims are persisted using the exact same
// dbo4yardius.ListingRequestDbo/NewListingRequestEntry shape as borrow
// requests).
func readClaim(t *testing.T, listingID, claimID string) *dbo4yardius.ListingRequestDbo {
	t.Helper()
	db, err := facade.GetSneatDB(userCtx(testUserID))
	if err != nil {
		t.Fatalf("failed to get db: %v", err)
	}
	entry := dbo4yardius.NewListingRequestEntry(testSpaceID, listingID, claimID)
	if err := db.Get(userCtx(testUserID), entry.Record); err != nil {
		t.Fatalf("failed to read claim %q of listing %q: %v", claimID, listingID, err)
	}
	return entry.Data
}

// readClaimLog reads a listing's transaction log via the current
// facade.GetSneatDB (set by newTestDBWithSpace).
func readClaimLog(t *testing.T, listingID string) []*dbo4yardius.TransactionLogEntryDbo {
	t.Helper()
	db, err := facade.GetSneatDB(userCtx(testUserID))
	if err != nil {
		t.Fatalf("failed to get db: %v", err)
	}
	return readLog(t, db, testSpaceID, listingID)
}
