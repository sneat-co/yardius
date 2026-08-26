package facade4yardius

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
)

// ListFriendSpacesRequest asks for the friend spaces of a space.
type ListFriendSpacesRequest struct {
	dto4spaceus.SpaceRequest
}

// FriendSpace is one friendship edge of the requested space.
type FriendSpace struct {
	ID coretypes.SpaceID `json:"id"`

	// Roles are the friendship roles of the edge ("friend" and/or
	// "neighbour").
	Roles []dbo4linkage.RelationshipRoleID `json:"roles"`

	// Title is the friend space's title; empty for family spaces (family
	// space titles are not published).
	Title string `json:"title,omitempty"`
}

// ListFriendSpacesResponse lists the friendship edges of the requested space.
type ListFriendSpacesResponse struct {
	FriendSpaces []FriendSpace `json:"friendSpaces"`
}

// ListFriendSpaces reads the friendship edges of a space from its linkage
// extension record (yardius/yardius-mvp#ac:befriend-two-spaces). Related
// space items follow the `m=spaceus&c=spaces&i={spaceID}@{spaceID}` ref
// convention (sneat-specs Decision 0002); only items carrying a friendship
// role ("friend"/"neighbour") are returned.
//
// Gates: any member of the space may list its friends (read-only — no adult
// role required). Non-members are rejected with facade.ErrUnauthorized.
func ListFriendSpaces(ctx facade.ContextWithUser, request ListFriendSpacesRequest) (response ListFriendSpacesResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	var db dal.DB
	if db, err = facade.GetSneatDB(ctx); err != nil {
		return
	}

	// Membership gate (read-only op, so no space worker transaction needed):
	// the acting user must be listed in the space record's UserIDs.
	space := dbo4spaceus.NewSpaceEntry(request.SpaceID)
	if err = db.Get(ctx, space.Record); err != nil {
		if record.IsNotFound(err) {
			return response, fmt.Errorf("%w: space not found: %s", facade.ErrBadRequest, request.SpaceID)
		}
		return response, fmt.Errorf("failed to get space record: %w", err)
	}
	if userID := ctx.User().GetUserID(); !slices.Contains(space.Data.UserIDs, userID) {
		return response, fmt.Errorf("%w: user %s is not a member of space %s", facade.ErrUnauthorized, userID, request.SpaceID)
	}

	_, linkageData, linkageRecord := linkageEntry(request.SpaceID)
	if err = db.Get(ctx, linkageRecord); err != nil {
		if record.IsNotFound(err) {
			return ListFriendSpacesResponse{}, nil // No linkage record — no friends yet.
		}
		return response, fmt.Errorf("failed to get linkage record of space %s: %w", request.SpaceID, err)
	}

	for itemID, item := range relatedSpaceItems(linkageData) {
		roles := friendshipRolesOfRelatedItem(item)
		if len(roles) == 0 {
			continue // Not a friendship edge.
		}
		response.FriendSpaces = append(response.FriendSpaces, FriendSpace{
			ID:    friendSpaceIDFromRefItemID(itemID),
			Roles: roles,
		})
	}
	slices.SortFunc(response.FriendSpaces, func(a, b FriendSpace) int {
		return strings.Compare(string(a.ID), string(b.ID))
	})

	// Best effort title enrichment: friend space records are readable
	// server-side; family space titles are empty by design.
	friendSpaceEntries := make([]dbo4spaceus.SpaceEntry, len(response.FriendSpaces))
	friendSpaceRecords := make([]record.Record, len(response.FriendSpaces))
	for i, friendSpace := range response.FriendSpaces {
		friendSpaceEntries[i] = dbo4spaceus.NewSpaceEntry(friendSpace.ID)
		friendSpaceRecords[i] = friendSpaceEntries[i].Record
	}
	if len(friendSpaceRecords) > 0 {
		if err = db.GetMulti(ctx, friendSpaceRecords); err != nil {
			return response, fmt.Errorf("failed to get friend space records: %w", err)
		}
		for i := range response.FriendSpaces {
			if friendSpaceEntries[i].Record.Exists() {
				response.FriendSpaces[i].Title = friendSpaceEntries[i].Data.Title
			}
		}
	}
	return response, nil
}
