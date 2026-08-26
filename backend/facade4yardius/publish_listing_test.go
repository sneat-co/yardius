package facade4yardius

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dal-go/record"
	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// Verifies: yardius/yardius-mvp#ac:persistence-layout (listing + log live
// under /spaces/{ownerSpaceID}/ext/yardius/...) and the publish round trip.
func TestPublishListing_PersistsListingAndLogUnderSpaceModulePath(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)
	request := newPublishRequest(assetID)
	request.Visibility = dbo4yardius.ListingVisibilityFriends

	published := mustPublish(t, ctx, request)
	if published.ID == "" {
		t.Fatal("PublishListing() returned an empty listing ID")
	}
	if published.Listing == nil {
		t.Fatal("PublishListing() returned a nil listing")
	}
	if published.Listing.AssetID != assetID {
		t.Errorf("assetID = %q, want %q", published.Listing.AssetID, assetID)
	}
	if published.Listing.Type != dbo4yardius.ListingTypeBorrow {
		t.Errorf("type = %q, want borrow", published.Listing.Type)
	}
	if published.Listing.State != dbo4yardius.StateAvailable {
		t.Errorf("state = %q, want available", published.Listing.State)
	}
	if published.Listing.Visibility != dbo4yardius.ListingVisibilityFriends {
		t.Errorf("visibility = %q, want friends", published.Listing.Visibility)
	}
	if published.Listing.CreatedAt.IsZero() {
		t.Error("createdAt was not stamped server-side (zero value)")
	}
	if published.Listing.CreatedBy != testUserID {
		t.Errorf("createdBy = %q, want %q", published.Listing.CreatedBy, testUserID)
	}

	// The listing must be readable at the RAW space-module path
	// /spaces/{ownerSpaceID}/ext/yardius/listings/{listingID} — the key is
	// built by hand here so the layout itself is asserted, not just the
	// helper's own key builder.
	rawKey := record.NewKeyWithParentAndID(
		record.NewKeyWithParentAndID(
			record.NewKeyWithID(dbo4spaceus.SpacesCollection, string(testSpaceID)),
			dbo4spaceus.SpaceModulesCollection, dbo4yardius.ExtensionID),
		dbo4yardius.ListingsCollection, published.ID)
	if got, want := rawKey.String(), fmt.Sprintf("spaces/%s/ext/yardius/listings/%s", testSpaceID, published.ID); got != want {
		t.Fatalf("raw key path = %q, want %q", got, want)
	}
	stored := new(dbo4yardius.ListingDbo)
	if err := db.Get(userCtx(ctx, testUserID), record.NewRecordWithData(rawKey, stored)); err != nil {
		t.Fatalf("listing is not stored at %q: %v", rawKey.String(), err)
	}
	if stored.AssetID != published.Listing.AssetID ||
		stored.Type != published.Listing.Type ||
		stored.State != published.Listing.State ||
		stored.Visibility != published.Listing.Visibility ||
		stored.CreatedBy != published.Listing.CreatedBy ||
		!stored.CreatedAt.Equal(published.Listing.CreatedAt) {
		t.Errorf("stored listing = %+v, want %+v", stored, published.Listing)
	}

	// The publish event is in the listing's log, under the same path.
	log := readLog(t, db, testSpaceID, published.ID)
	if len(log) != 1 {
		t.Fatalf("transaction log has %d entries, want 1", len(log))
	}
	entry := log[0]
	if entry.Event != dbo4yardius.EventPublish {
		t.Errorf("log event = %q, want publish", entry.Event)
	}
	if entry.At.IsZero() {
		t.Error("log entry timestamp is zero")
	}
	if entry.ActingMemberSpaceID != string(testSpaceID) {
		t.Errorf("actingMemberSpaceID = %q, want %q", entry.ActingMemberSpaceID, testSpaceID)
	}
	if entry.ActingMemberID != testUserID {
		t.Errorf("actingMemberID = %q, want %q", entry.ActingMemberID, testUserID)
	}
}

// Verifies: yardius/yardius-mvp#ac:persistence-layout (writes are rejected
// for non-members of the owning Space): a non-member cannot publish.
func TestPublishListing_NonMemberRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)

	response, err := PublishListing(userCtx(ctx, nonMemberUserID), newPublishRequest(assetID))
	if !errors.Is(err, facade.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
	if response.ID != "" || response.Listing != nil {
		t.Errorf("expected zero response for non-member, got: %+v", response)
	}
	if got := countListings(t, db, testSpaceID); got != 0 {
		t.Errorf("non-member write persisted %d listing(s), want 0", got)
	}
}

// Verifies: yardius/yardius-mvp#ac:visibility-ceiling-enforced,
// yardius/yardius-mvp#ac:private-listing-on-private-asset.
// The full 6×3 ceiling matrix: every asset visibility × every listing
// visibility, with the 18 expectations hardcoded from
// REQ listing-visibility-ceiling (independently of the production map).
func TestPublishListing_VisibilityCeilingMatrix(t *testing.T) {
	allowed := map[const4assetus.Visibility]map[dbo4yardius.ListingVisibility]bool{
		const4assetus.VisibilityPrivate:          {"private": true, "members": false, "friends": false},
		const4assetus.VisibilityFamily:           {"private": true, "members": true, "friends": false},
		const4assetus.VisibilitySpecificSpace:    {"private": true, "members": false, "friends": false},
		const4assetus.VisibilityFriends:          {"private": true, "members": true, "friends": true},
		const4assetus.VisibilityFriendsOfFriends: {"private": true, "members": true, "friends": true},
		const4assetus.VisibilityPublic:           {"private": true, "members": true, "friends": true},
	}
	for assetVisibility, listingVisibilities := range allowed {
		for listingVisibility, want := range listingVisibilities {
			t.Run(fmt.Sprintf("%s asset with %s listing", assetVisibility, listingVisibility), func(t *testing.T) {
				ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
				assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, assetVisibility)
				request := newPublishRequest(assetID)
				request.Visibility = listingVisibility

				response, err := PublishListing(userCtx(ctx, testUserID), request)
				if want {
					if err != nil {
						t.Fatalf("expected publish to be allowed, got: %v", err)
					}
					if response.Listing.Visibility != listingVisibility {
						t.Errorf("visibility = %q, want %q", response.Listing.Visibility, listingVisibility)
					}
					return
				}
				if !errors.Is(err, ErrListingVisibilityNotAllowed) {
					t.Fatalf("expected ErrListingVisibilityNotAllowed, got: %v", err)
				}
				if !strings.Contains(err.Error(), "raise the asset's visibility in Assetus first") {
					t.Errorf("rejection is not actionable: %v", err)
				}
				if got := countListings(t, db, testSpaceID); got != 0 {
					t.Errorf("rejected publish persisted %d listing(s), want 0", got)
				}
			})
		}
	}
}

// Verifies: yardius/yardius-mvp#ac:no-second-open-listing. A second open
// listing for the same asset is rejected with an error naming the existing
// open Listing.
func TestPublishListing_SecondOpenListingRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)
	first := mustPublish(t, ctx, newPublishRequest(assetID))

	second, err := PublishListing(userCtx(ctx, testUserID), newPublishRequest(assetID))
	if !errors.Is(err, ErrAssetAlreadyListed) {
		t.Fatalf("expected ErrAssetAlreadyListed, got: %v", err)
	}
	if !strings.Contains(err.Error(), first.ID) {
		t.Errorf("rejection does not name the existing open listing %q: %v", first.ID, err)
	}
	if second.ID != "" || second.Listing != nil {
		t.Errorf("expected zero response, got: %+v", second)
	}
	if got := countListings(t, db, testSpaceID); got != 1 {
		t.Errorf("space has %d listings, want only the first one", got)
	}
}

// Publishing the same asset again AFTER the open listing is closed is allowed
// (REQ owner-cancel: publishing again after close is allowed).
func TestPublishListing_PublishAfterCancelAllowed(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)

	first := mustPublish(t, ctx, newPublishRequest(assetID))
	mustCancel(t, ctx, testSpaceID, first.ID)
	second := mustPublish(t, ctx, newPublishRequest(assetID))

	if second.ID == first.ID {
		t.Errorf("re-publish reused listing ID %q", first.ID)
	}
	if got := readListing(t, db, testSpaceID, first.ID).State; got != dbo4yardius.StateClosed {
		t.Errorf("first listing state = %q, want closed", got)
	}
	if got := readListing(t, db, testSpaceID, second.ID).State; got != dbo4yardius.StateAvailable {
		t.Errorf("second listing state = %q, want available", got)
	}
}

// Publish requires the asset's Assetus ownership status to be `active`.
func TestPublishListing_RequiresActiveAssetStatus(t *testing.T) {
	for _, status := range []const4assetus.Status{
		const4assetus.StatusDraft,
		const4assetus.StatusTransferred,
		const4assetus.StatusArchived,
		const4assetus.StatusDisposed,
		const4assetus.StatusLost,
	} {
		t.Run(string(status), func(t *testing.T) {
			ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
			assetID := seedAsset(t, ctx, testSpaceID, status, const4assetus.VisibilityPublic)

			_, err := PublishListing(userCtx(ctx, testUserID), newPublishRequest(assetID))
			if !errors.Is(err, ErrAssetNotActive) {
				t.Fatalf("expected ErrAssetNotActive, got: %v", err)
			}
			if got := countListings(t, db, testSpaceID); got != 0 {
				t.Errorf("rejected publish persisted %d listing(s), want 0", got)
			}
		})
	}
}

// The asset must be owned by the publishing Space: an asset of another Space
// is not found under the owner path and the publish is rejected.
func TestPublishListing_AssetOfAnotherSpaceRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	const otherSpaceID = "space2"
	seedSpace(t, db, otherSpaceID, testUserID)
	assetID := seedAsset(t, ctx, otherSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)

	_, err := PublishListing(userCtx(ctx, testUserID), newPublishRequest(assetID))
	if !errors.Is(err, ErrAssetNotFound) {
		t.Fatalf("expected ErrAssetNotFound, got: %v", err)
	}
}

// An omitted listing visibility defaults to `members` (REQ
// listing-visibility-ceiling / DEFAULT_LISTING_VISIBILITY).
func TestPublishListing_DefaultsVisibilityToMembers(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityFamily)
	request := newPublishRequest(assetID)
	request.Visibility = ""

	published := mustPublish(t, ctx, request)
	if published.Listing.Visibility != dbo4yardius.ListingVisibilityMembers {
		t.Errorf("visibility = %q, want the members default", published.Listing.Visibility)
	}
}

func TestPublishListing_ValidatesRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	assetID := seedAsset(t, ctx, testSpaceID, const4assetus.StatusActive, const4assetus.VisibilityPublic)
	for name, mutate := range map[string]func(*PublishListingRequest){
		"missing spaceID":    func(r *PublishListingRequest) { r.SpaceID = "" },
		"missing assetID":    func(r *PublishListingRequest) { r.AssetID = "" },
		"missing type":       func(r *PublishListingRequest) { r.Type = "" },
		"unknown type":       func(r *PublishListingRequest) { r.Type = "sell" },
		"unknown visibility": func(r *PublishListingRequest) { r.Visibility = "everyone" },
	} {
		t.Run(name, func(t *testing.T) {
			request := newPublishRequest(assetID)
			mutate(&request)
			if _, err := PublishListing(userCtx(ctx, testUserID), request); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
