// Space friendship operations (yardius/yardius-mvp#ac:befriend-two-spaces).
//
// A "friendship" is a symmetric space↔space relationship edge ("friend" or
// "neighbour") stored on each space's linkage extension record at
// /spaces/{spaceID}/ext/linkage. Friendship is NON-JOINING:
// establishing or removing an edge never touches membership records.
//
// Adult-member gate: the platform models member roles as strings on both the
// contactus member brief and the user's own space brief
// (dbo4userus.UserSpaceBrief.Roles, mirrored from contactus by
// spaceus/facade4spaceus on space creation/join — family space creators get
// const4contactus.SpaceMemberRoleAdult). Yardius gates friendship management
// on the acting user's space brief containing the "adult" role.
// SEAM: members whose brief was written without an age-group role (e.g. some
// legacy joins) will be rejected until their roles are backfilled.
package facade4yardius

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/linkage/const4linkage"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/const4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/validation"
)

// Yardius-local space↔space relationship role constants.
// These were removed from dbo4linkage in sneat-core-modules v0.46.2
// (RelationshipRoleID is now a plain string alias, no friend/neighbour
// pre-defined values in core). Defined here so every friendship file shares
// the same literals without re-introducing a core dependency on them.
const (
	RelationshipRoleFriend    dbo4linkage.RelationshipRoleID = "friend"
	RelationshipRoleNeighbour dbo4linkage.RelationshipRoleID = "neighbour"
)

// InviteTypeSpaceFriendship is the yardius invite type stored on friendship
// invite records. Core-modules v0.46.2 removed InviteTypeSpaceFriendship; we
// store friendship invites as "mass" invites (link channel, no specific
// recipient) and identify them via the inviting SpaceID + Roles fields.
// This constant is used by production code and the test assertions alike.
const InviteTypeSpaceFriendship = "mass"

// ErrNotAdultMember is returned when the acting user is a member of the space
// but does not have the `adult` member role required to manage friendships.
var ErrNotAdultMember = errors.New("only an adult member of the space can manage space friendships")

// ErrFriendshipNotFound is returned when a friendship edge to the given space
// does not exist on either side.
var ErrFriendshipNotFound = errors.New("friendship not found")

// friendshipRoles are the space↔space relationship roles yardius treats as a
// "friendship" edge.
var friendshipRoles = []dbo4linkage.RelationshipRoleID{
	RelationshipRoleFriend,
	RelationshipRoleNeighbour,
}

// validateFriendshipRole validates an optional role request field.
func validateFriendshipRole(role dbo4linkage.RelationshipRoleID) error {
	if role != "" && !slices.Contains(friendshipRoles, role) {
		return validation.NewErrBadRequestFieldValue("role",
			fmt.Sprintf("unsupported space friendship role %q, supported: %v", role, friendshipRoles))
	}
	return nil
}

// requireAdultSpaceMember verifies the acting user is a member of the given
// space with the `adult` role (see the package comment for the design).
// Membership itself is checked against the user's own record — the same
// source facade4invitus.ClaimSpaceFriendshipInvite uses.
func requireAdultSpaceMember(ctx context.Context, getter dal.ReadSession, userID string, spaceID coretypes.SpaceID) error {
	user, err := dal4userus.GetUserByID(ctx, getter, userID)
	if err != nil {
		if record.IsNotFound(err) {
			return fmt.Errorf("%w: user record not found: %s", facade.ErrUnauthorized, userID)
		}
		return fmt.Errorf("failed to get user record: %w", err)
	}
	spaceBrief := user.Data.GetUserSpaceInfoByID(spaceID)
	if spaceBrief == nil {
		return fmt.Errorf("%w: user %s is not a member of space %s", facade.ErrUnauthorized, userID, spaceID)
	}
	if !slices.Contains(spaceBrief.Roles, const4contactus.SpaceMemberRoleAdult) {
		return fmt.Errorf("%w: user %s is not an adult member of space %s", ErrNotAdultMember, userID, spaceID)
	}
	return nil
}

// linkageEntry addresses a space's linkage extension record
// (/spaces/{spaceID}/ext/linkage) that stores the friendship edges.
func linkageEntry(spaceID coretypes.SpaceID) (*record.Key, *dbo4linkage.WithRelatedAndIDs, record.Record) {
	key := dbo4spaceus.NewSpaceModuleKey(spaceID, const4linkage.ExtensionID)
	data := new(dbo4linkage.WithRelatedAndIDs)
	return key, data, record.NewRecordWithData(key, data)
}

// friendSpaceIDFromRefItemID converts a linkage related-item ID back to the
// referenced space ID. Space→space refs use the
// `m=spaceus&c=spaces&i={spaceID}@{spaceID}` convention
// (facade4linkage.NewSpaceItemRef, sneat-specs Decision 0002), so the item ID
// is `{spaceID}@{spaceID}`; a bare `{spaceID}` (no separator) is tolerated.
func friendSpaceIDFromRefItemID(itemID string) coretypes.SpaceID {
	if i := strings.Index(itemID, dbo4linkage.SpaceItemIDSeparator); i >= 0 {
		return coretypes.SpaceID(itemID[i+1:])
	}
	return coretypes.SpaceID(itemID)
}

// friendshipRolesOfRelatedItem returns which friendship roles the related item
// carries, in the stable order of friendshipRoles; empty when the item is not
// a friendship edge.
func friendshipRolesOfRelatedItem(item *dbo4linkage.RelatedItem) (roles []dbo4linkage.RelationshipRoleID) {
	if item == nil {
		return
	}
	for _, role := range friendshipRoles {
		if _, ok := item.RolesOfItem[role]; ok {
			roles = append(roles, role)
		}
	}
	return
}

// relatedSpaceItems returns the space→space related items of a linkage record
// (may be nil).
func relatedSpaceItems(data *dbo4linkage.WithRelatedAndIDs) dbo4linkage.RelatedItems {
	if data == nil {
		return nil
	}
	relatedCollections := data.Related[string(const4spaceus.ExtensionID)]
	if relatedCollections == nil {
		return nil
	}
	return relatedCollections[dbo4spaceus.SpacesCollection]
}

// newSpaceItemRef returns an ItemRef pointing at a space record within the
// spaceus extension. Space→space refs use the {spaceID}@{spaceID} ItemID
// convention (sneat-specs Decision 0002).
// This replaces the removed facade4linkage.NewSpaceItemRef (removed in
// sneat-core-modules v0.46.2).
func newSpaceItemRef(spaceID coretypes.SpaceID) dbo4linkage.ItemRef {
	return dbo4linkage.NewFullItemRef(const4spaceus.ExtensionID, dbo4spaceus.SpacesCollection, spaceID, string(spaceID))
}

// getFriendshipEdge returns the related item of the friendship edge from
// spaceID to friendSpaceID, or nil when there is none.
func getFriendshipEdge(data *dbo4linkage.WithRelatedAndIDs, friendSpaceID coretypes.SpaceID) *dbo4linkage.RelatedItem {
	item := relatedSpaceItems(data)[newSpaceItemRef(friendSpaceID).ItemID]
	if len(friendshipRolesOfRelatedItem(item)) == 0 {
		return nil
	}
	return item
}
