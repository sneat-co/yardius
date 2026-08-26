package facade4yardius

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// AvailableListingSource labels how the caller can see a returned listing.
type AvailableListingSource string

const (
	// AvailableListingSourceMember: the listing is owned by a Space the caller
	// is a member of.
	AvailableListingSourceMember AvailableListingSource = "member"
	// AvailableListingSourceFriend: the listing is owned by a direct friend
	// Space of one of the caller's member Spaces and its visibility is friends.
	AvailableListingSourceFriend AvailableListingSource = "friend"
)

// AvailableListing is one open listing visible to the caller, labelled by its
// owning Space and how the caller can see it.
type AvailableListing struct {
	SpaceID    coretypes.SpaceID             `json:"spaceID"`
	SpaceTitle string                        `json:"spaceTitle,omitempty"`
	ListingID  string                        `json:"listingID"`
	AssetID    string                        `json:"assetID"`
	Type       dbo4yardius.ListingType       `json:"type"`
	State      dbo4yardius.ListingState      `json:"state"`
	Visibility dbo4yardius.ListingVisibility `json:"visibility"`
	Source     AvailableListingSource        `json:"source"`
}

// GetAvailableListingsRequest asks for the listings available to the caller.
// The caller is resolved from the authenticated context; the MVP endpoint has
// no request fields — it returns everything visible to the caller across their
// member Spaces and those Spaces' direct friend edges.
type GetAvailableListingsRequest struct{}

// GetAvailableListingsResponse is the backend-mediated discovery result.
type GetAvailableListingsResponse struct {
	Listings []AvailableListing `json:"listings"`
}

// GetAvailableListings resolves the caller's member Spaces and their direct
// friend edges server-side and returns the open listings visible to the caller
// across them (yardius/yardius-mvp#ac:listings-endpoint-scope):
//   - from each member Space: every open listing (in the MVP a member sees
//     private / members / friends visibility alike);
//   - from each direct friend Space the caller is NOT also a member of: only
//     open listings whose visibility is `friends`.
//
// Friends-of-friends and non-friend Spaces are excluded by construction — the
// query only ever reads the caller's own Spaces and their direct friend edges,
// never traversing beyond one hop. This is the SOLE read path for cross-Space
// listings; clients cannot read foreign-space yardius records directly (denied
// by firestore.rules, yardius/yardius-mvp#ac:no-direct-foreign-reads).
func GetAvailableListings(ctx facade.ContextWithUser, _ GetAvailableListingsRequest) (response GetAvailableListingsResponse, err error) {
	userID := ctx.User().GetUserID()
	if userID == "" {
		return response, fmt.Errorf("%w: no authenticated user", facade.ErrUnauthorized)
	}
	var db dal.DB
	if db, err = facade.GetSneatDB(ctx); err != nil {
		return
	}

	// Resolve the caller's member Spaces from their own user record.
	user, err := dal4userus.GetUserByID(ctx, db, userID)
	if err != nil {
		if record.IsNotFound(err) {
			return response, nil // No user record — nothing is visible yet.
		}
		return response, fmt.Errorf("failed to get user record: %w", err)
	}
	memberSpaceIDs := make([]coretypes.SpaceID, 0, len(user.Data.Spaces))
	memberSet := make(map[coretypes.SpaceID]bool, len(user.Data.Spaces))
	for spaceID := range user.Data.Spaces {
		sid := coretypes.SpaceID(spaceID)
		memberSpaceIDs = append(memberSpaceIDs, sid)
		memberSet[sid] = true
	}
	slices.Sort(memberSpaceIDs)

	var listings []AvailableListing

	// Member Spaces: every open listing is visible to a member.
	for _, spaceID := range memberSpaceIDs {
		open, err := openListingsOfSpace(ctx, db, spaceID)
		if err != nil {
			return response, err
		}
		for _, ol := range open {
			listings = append(listings, newAvailableListing(spaceID, "", ol, AvailableListingSourceMember))
		}
	}

	// Direct friend Spaces (union across member Spaces, minus member Spaces
	// themselves): only `friends`-visible open listings are visible to the caller.
	friendSpaceIDs, err := directFriendSpaces(ctx, db, memberSpaceIDs, memberSet)
	if err != nil {
		return response, err
	}
	for _, spaceID := range friendSpaceIDs {
		open, err := openListingsOfSpace(ctx, db, spaceID)
		if err != nil {
			return response, err
		}
		title := friendSpaceTitle(ctx, db, spaceID)
		for _, ol := range open {
			if ol.Data.Visibility != dbo4yardius.ListingVisibilityFriends {
				continue
			}
			listings = append(listings, newAvailableListing(spaceID, title, ol, AvailableListingSourceFriend))
		}
	}

	// Deterministic order: by owning Space, then listing ID.
	sort.SliceStable(listings, func(i, j int) bool {
		if listings[i].SpaceID != listings[j].SpaceID {
			return listings[i].SpaceID < listings[j].SpaceID
		}
		return listings[i].ListingID < listings[j].ListingID
	})
	response.Listings = listings
	return response, nil
}

// openListing is a loaded open listing with its ID.
type openListing struct {
	ID   string
	Data *dbo4yardius.ListingDbo
}

// newAvailableListing projects a loaded listing into the discovery result.
func newAvailableListing(spaceID coretypes.SpaceID, title string, ol openListing, source AvailableListingSource) AvailableListing {
	return AvailableListing{
		SpaceID:    spaceID,
		SpaceTitle: title,
		ListingID:  ol.ID,
		AssetID:    ol.Data.AssetID,
		Type:       ol.Data.Type,
		State:      ol.Data.State,
		Visibility: ol.Data.Visibility,
		Source:     source,
	}
}

// openListingsOfSpace returns a Space's open listings by reading its yardius
// module open-listing index (YardiusSpaceDbo.OpenListingIDByAssetID) and loading
// each listing by key. Index-driven GET-by-key rather than a collection scan so
// it is parent-correct under the in-memory test adapter (which ignores parent
// keys for collection queries) and cheap in production.
func openListingsOfSpace(ctx context.Context, db dal.ReadSession, spaceID coretypes.SpaceID) ([]openListing, error) {
	moduleData := new(dbo4yardius.YardiusSpaceDbo)
	moduleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, dbo4yardius.ExtensionID)
	if err := db.Get(ctx, record.NewRecordWithData(moduleKey, moduleData)); err != nil {
		if record.IsNotFound(err) {
			return nil, nil // No yardius module entry — no open listings.
		}
		return nil, fmt.Errorf("failed to get yardius module entry of space %s: %w", spaceID, err)
	}
	if len(moduleData.OpenListingIDByAssetID) == 0 {
		return nil, nil
	}
	listingIDs := make([]string, 0, len(moduleData.OpenListingIDByAssetID))
	for _, listingID := range moduleData.OpenListingIDByAssetID {
		listingIDs = append(listingIDs, listingID)
	}
	slices.Sort(listingIDs)

	entries := make([]dbo4yardius.ListingEntry, len(listingIDs))
	records := make([]record.Record, len(listingIDs))
	for i, listingID := range listingIDs {
		entries[i] = dbo4yardius.NewListingEntry(spaceID, listingID)
		records[i] = entries[i].Record
	}
	if err := db.GetMulti(ctx, records); err != nil {
		return nil, fmt.Errorf("failed to load listings of space %s: %w", spaceID, err)
	}
	result := make([]openListing, 0, len(entries))
	for i := range entries {
		if !entries[i].Record.Exists() {
			continue // index/listing drift — skip defensively
		}
		if !entries[i].Data.IsOpen() {
			continue // defensive: the index should only hold open listings
		}
		result = append(result, openListing{ID: entries[i].ID, Data: entries[i].Data})
	}
	return result, nil
}

// directFriendSpaces returns the union of direct friend Spaces across the given
// member Spaces, excluding any Space in memberSet (a Space the caller is already
// a member of is covered by the member branch). One hop only — no
// friends-of-friends traversal.
func directFriendSpaces(ctx context.Context, db dal.ReadSession, memberSpaceIDs []coretypes.SpaceID, memberSet map[coretypes.SpaceID]bool) ([]coretypes.SpaceID, error) {
	seen := make(map[coretypes.SpaceID]bool)
	var result []coretypes.SpaceID
	for _, spaceID := range memberSpaceIDs {
		_, linkageData, linkageRecord := linkageEntry(spaceID)
		if err := db.Get(ctx, linkageRecord); err != nil {
			if record.IsNotFound(err) {
				continue // no friends for this space
			}
			return nil, fmt.Errorf("failed to get linkage record of space %s: %w", spaceID, err)
		}
		for itemID, item := range relatedSpaceItems(linkageData) {
			if len(friendshipRolesOfRelatedItem(item)) == 0 {
				continue // not a friendship edge
			}
			friendID := friendSpaceIDFromRefItemID(itemID)
			if memberSet[friendID] || seen[friendID] {
				continue
			}
			seen[friendID] = true
			result = append(result, friendID)
		}
	}
	slices.Sort(result)
	return result, nil
}

// friendSpaceTitle best-effort loads a friend Space's title (empty on any miss;
// family space titles are empty by design).
func friendSpaceTitle(ctx context.Context, db dal.ReadSession, spaceID coretypes.SpaceID) string {
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	if err := db.Get(ctx, space.Record); err != nil {
		return ""
	}
	return space.Data.Title
}
