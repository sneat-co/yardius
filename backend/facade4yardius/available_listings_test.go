package facade4yardius

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// Discovery-scope fixture spaces (yardius/yardius-mvp#ac:listings-endpoint-scope).
const (
	dvHome     coretypes.SpaceID = "dvhome"     // viewer is a member.
	dvFriend   coretypes.SpaceID = "dvfriend"   // direct friend of home.
	dvStranger coretypes.SpaceID = "dvstranger" // no edge to home (non-friend).
	dvFoF      coretypes.SpaceID = "dvfof"      // friend of dvFriend only (friend-of-friend).

	dvViewer = "dvviewer" // member of dvHome only.
)

// discoverySpec is one listing to seed for the discovery-scope tests.
type discoverySpec struct {
	listingID  string
	assetID    string
	visibility dbo4yardius.ListingVisibility
}

// seedDiscoveryListings seeds space listings and the space's yardius module
// open-listing index in one shot (the plain seedListing helper OVERWRITES the
// module entry per call, so it can't build a multi-listing index).
func seedDiscoveryListings(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, specs ...discoverySpec) {
	t.Helper()
	now := time.Now()
	index := make(map[string]string, len(specs))
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for _, s := range specs {
			entry := dbo4yardius.NewListingEntry(spaceID, s.listingID)
			*entry.Data = dbo4yardius.ListingDbo{
				AssetID:    s.assetID,
				Type:       dbo4yardius.ListingTypeBorrow,
				State:      dbo4yardius.StateAvailable,
				Visibility: s.visibility,
				CreatedAt:  now,
				CreatedBy:  "seed",
			}
			if err := entry.Data.Validate(); err != nil {
				t.Fatalf("seed discovery listing %q invalid: %v", s.listingID, err)
			}
			if err := tx.Insert(ctx, entry.Record); err != nil {
				return err
			}
			index[s.assetID] = s.listingID
		}
		moduleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, dbo4yardius.ExtensionID)
		moduleData := &dbo4yardius.YardiusSpaceDbo{OpenListingIDByAssetID: index}
		moduleData.CreatedAt = now
		moduleData.CreatedBy = "seed"
		return tx.Set(ctx, record.NewRecordWithData(moduleKey, moduleData))
	}); err != nil {
		t.Fatalf("seedDiscoveryListings(%s): %v", spaceID, err)
	}
}

// seedFriendship establishes a symmetric friend edge between two spaces using
// the yardius-local addSpaceFriendshipEdgeTx helper (the same primitive the
// friendship accept flow uses).
func seedFriendship(t *testing.T, db dal.DB, spaceA, spaceB coretypes.SpaceID) {
	t.Helper()
	now := time.Now()
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return addSpaceFriendshipEdgeTx(ctx, tx, now, "seed", spaceA, spaceB, RelationshipRoleFriend)
	}); err != nil {
		t.Fatalf("seedFriendship(%s,%s): %v", spaceA, spaceB, err)
	}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return addSpaceFriendshipEdgeTx(ctx, tx, now, "seed", spaceB, spaceA, RelationshipRoleFriend)
	}); err != nil {
		t.Fatalf("seedFriendship(%s,%s): %v", spaceA, spaceB, err)
	}
}

// newDiscoveryTestDB builds the member/friend/non-friend/friend-of-friend
// fixture. It wraps the memory DB in the path-aware decorator because these are
// inherently multi-space tests (see friendship_pathdb_test.go).
func newDiscoveryTestDB(t *testing.T) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()

	seedSpace(t, db, dvHome, dvViewer)
	seedSpace(t, db, dvFriend, "frienduser")
	seedSpace(t, db, dvStranger, "strangeruser")
	seedSpace(t, db, dvFoF, "fofuser")

	// The viewer is a member of dvHome only.
	seedFriendshipUser(t, db, dvViewer, map[coretypes.SpaceID][]string{dvHome: fsMemberRoles(true)})

	// Edges: home↔friend (direct) and friend↔fof (so fof is a friend-of-friend
	// of home, reachable only by traversing dvFriend — which discovery must not do).
	seedFriendship(t, db, dvHome, dvFriend)
	seedFriendship(t, db, dvFriend, dvFoF)

	// Home (member): all three visibilities are visible to the viewer.
	seedDiscoveryListings(t, db, dvHome,
		discoverySpec{"h-private", "asset-h1", dbo4yardius.ListingVisibilityPrivate},
		discoverySpec{"h-members", "asset-h2", dbo4yardius.ListingVisibilityMembers},
		discoverySpec{"h-friends", "asset-h3", dbo4yardius.ListingVisibilityFriends},
	)
	// Friend (direct): only the friends-visible listing is visible to the viewer.
	seedDiscoveryListings(t, db, dvFriend,
		discoverySpec{"f-private", "asset-f1", dbo4yardius.ListingVisibilityPrivate},
		discoverySpec{"f-members", "asset-f2", dbo4yardius.ListingVisibilityMembers},
		discoverySpec{"f-friends", "asset-f3", dbo4yardius.ListingVisibilityFriends},
	)
	// Stranger (non-friend): nothing is visible, even a friends listing.
	seedDiscoveryListings(t, db, dvStranger,
		discoverySpec{"s-friends", "asset-s1", dbo4yardius.ListingVisibilityFriends},
	)
	// Friend-of-friend: nothing is visible (no traversal beyond direct edges).
	seedDiscoveryListings(t, db, dvFoF,
		discoverySpec{"fof-friends", "asset-x1", dbo4yardius.ListingVisibilityFriends},
	)
	return facade.WithSneatDB(context.Background(), db), db
}

// listingKey identifies a returned listing for set comparison.
type listingKey struct {
	spaceID   coretypes.SpaceID
	listingID string
	source    AvailableListingSource
}

func resultSet(response GetAvailableListingsResponse) map[listingKey]AvailableListing {
	m := make(map[listingKey]AvailableListing, len(response.Listings))
	for _, l := range response.Listings {
		m[listingKey{l.SpaceID, l.ListingID, l.Source}] = l
	}
	return m
}

// TestGetAvailableListings_Scope proves the member/friend/non-friend/FoF matrix
// (yardius/yardius-mvp#ac:listings-endpoint-scope).
func TestGetAvailableListings_Scope(t *testing.T) {
	ctx, _ := newDiscoveryTestDB(t)

	response, err := GetAvailableListings(userCtx(ctx, dvViewer), GetAvailableListingsRequest{})
	if err != nil {
		t.Fatalf("GetAvailableListings() error: %v", err)
	}
	got := resultSet(response)

	want := []listingKey{
		{dvHome, "h-private", AvailableListingSourceMember},
		{dvHome, "h-members", AvailableListingSourceMember},
		{dvHome, "h-friends", AvailableListingSourceMember},
		{dvFriend, "f-friends", AvailableListingSourceFriend},
	}
	for _, w := range want {
		if _, ok := got[w]; !ok {
			t.Errorf("expected listing %+v to be visible, but it was not", w)
		}
	}

	// Nothing else may appear: friend-space members/private, stranger, and
	// friend-of-friend listings are all excluded.
	forbidden := []string{"f-members", "f-private", "s-friends", "fof-friends"}
	for _, l := range response.Listings {
		for _, f := range forbidden {
			if l.ListingID == f {
				t.Errorf("listing %q (space %s) must NOT be visible to the viewer", l.ListingID, l.SpaceID)
			}
		}
	}
	if len(response.Listings) != len(want) {
		t.Errorf("got %d listings, want exactly %d: %+v", len(response.Listings), len(want), response.Listings)
	}
}

// TestGetAvailableListings_FriendSpaceLabelled checks friend-space listings are
// labelled by their owning Space (title enrichment).
func TestGetAvailableListings_FriendSpaceLabelled(t *testing.T) {
	ctx, _ := newDiscoveryTestDB(t)
	response, err := GetAvailableListings(userCtx(ctx, dvViewer), GetAvailableListingsRequest{})
	if err != nil {
		t.Fatalf("GetAvailableListings() error: %v", err)
	}
	got := resultSet(response)
	friendListing, ok := got[listingKey{dvFriend, "f-friends", AvailableListingSourceFriend}]
	if !ok {
		t.Fatalf("friend listing not returned")
	}
	if friendListing.SpaceID != dvFriend {
		t.Errorf("friend listing SpaceID = %q, want %q", friendListing.SpaceID, dvFriend)
	}
	if friendListing.SpaceTitle == "" {
		t.Errorf("friend listing SpaceTitle should be enriched, got empty")
	}
	if friendListing.AssetID != "asset-f3" {
		t.Errorf("friend listing AssetID = %q, want asset-f3", friendListing.AssetID)
	}
}

// TestGetAvailableListings_NoUserRecord returns empty (not an error) when the
// caller has no user record yet.
func TestGetAvailableListings_NoUserRecord(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	ctx := facade.WithSneatDB(context.Background(), db)
	response, err := GetAvailableListings(userCtx(ctx, "ghost"), GetAvailableListingsRequest{})
	if err != nil {
		t.Fatalf("GetAvailableListings() error: %v", err)
	}
	if len(response.Listings) != 0 {
		t.Errorf("expected no listings for a user with no record, got %d", len(response.Listings))
	}
}
