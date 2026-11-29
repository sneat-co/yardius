package facade4yardius

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/const4linkage"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/validation"
)

// AcceptFriendshipInviteRequest asks to accept a friendship invite on
// behalf of one of the claimer's own family spaces.
type AcceptFriendshipInviteRequest struct {
	InviteID string `json:"inviteID"`
	Pin      string `json:"pin"`

	// ToSpaceID is the claimer's own space that accepts the friendship.
	ToSpaceID coretypes.SpaceID `json:"toSpaceID"`
}

// Validate validates the request.
func (v AcceptFriendshipInviteRequest) Validate() error {
	if v.InviteID == "" {
		return validation.NewErrRequestIsMissingRequiredField("inviteID")
	}
	if v.Pin == "" {
		return validation.NewErrRequestIsMissingRequiredField("pin")
	}
	if v.ToSpaceID == "" {
		return validation.NewErrRequestIsMissingRequiredField("toSpaceID")
	}
	return nil
}

// AcceptFriendshipInviteResponse names the two now-befriended spaces.
type AcceptFriendshipInviteResponse struct {
	// InvitingSpaceID is the space that created the invite.
	InvitingSpaceID coretypes.SpaceID `json:"invitingSpaceID"`
	// ToSpaceID is the claimer's space that accepted the friendship.
	ToSpaceID coretypes.SpaceID `json:"toSpaceID"`
	// Role is the established space↔space relationship role.
	Role dbo4linkage.RelationshipRoleID `json:"role"`
}

// AcceptFriendshipInvite accepts a friendship invite
// (yardius/yardius-mvp#ac:befriend-two-spaces). This is a NON-JOINING accept:
// on success a symmetric friendship edge exists between the inviting space and
// request.ToSpaceID (visible from both sides). The claimer is NOT added to the
// inviting space and nobody from the inviting space joins the claimer's space —
// no membership record is touched at all.
//
// Gates: yardius requires the claimer to be an ADULT member of the space they
// accept for (requireAdultSpaceMember).
func AcceptFriendshipInvite(ctx facade.ContextWithUser, request AcceptFriendshipInviteRequest) (response AcceptFriendshipInviteResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	// The adult gate reads the claimer's user record; the actual membership check
	// inside the transaction re-reads it transactionally to verify membership.
	if err = requireAdultSpaceMember(ctx, nil, ctx.User().GetUserID(), request.ToSpaceID); err != nil {
		return
	}
	uid := ctx.User().GetUserID()

	var db dal.DB
	if db, err = facade.GetSneatDB(ctx); err != nil {
		return
	}
	now := time.Now()

	err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		// 1. Load and validate the invite.
		invite := facade4invitus.NewInviteEntry(request.InviteID)
		if err = tx.Get(ctx, invite.Record); err != nil {
			return fmt.Errorf("failed to get invite record: %w", err)
		}
		// The pin comes first, so a caller without it learns nothing about
		// what kind of invite an ID is.
		if invite.Data.Pin != request.Pin {
			return facade4invitus.ErrInvitePinDoesNotMatch
		}
		if invite.Data.Type != InviteTypeSpaceFriendship {
			return fmt.Errorf("%w: invite type expected to be '%s', got: '%s'",
				facade.ErrBadRequest, InviteTypeSpaceFriendship, invite.Data.Type)
		}
		// ext/invitus/invites also holds platform and product-owned mass
		// invites, so the type alone does not make an invite a friendship one.
		if !isFriendshipInvite(invite.Data) {
			return fmt.Errorf("%w: not a space friendship invite", facade.ErrBadRequest)
		}
		// The platform's create_mass_invite endpoint lets any member of a space
		// store a mass invite with a friendship role. Only an invite whose
		// sender is still an adult member of the inviting space befriends it.
		if err = requireAdultSpaceMember(ctx, tx, invite.Data.FromUserID, invite.Data.SpaceID); err != nil {
			if errors.Is(err, facade.ErrUnauthorized) || errors.Is(err, ErrNotAdultMember) {
				// A fixed message: the inner error names the sender's user ID.
				return fmt.Errorf("%w: the invite's sender is not an adult member of the inviting space",
					facade.ErrBadRequest)
			}
			return fmt.Errorf("failed to check the invite's sender: %w", err)
		}
		if !invite.Data.Expires.IsZero() && invite.Data.Expires.Before(now) {
			return facade4invitus.ErrInviteExpired
		}
		switch invite.Data.Status {
		case dbo4invitus.InviteStatusAccepted:
			return facade4invitus.ErrInviteAlreadyAccepted
		case dbo4invitus.InviteStatusRevoked:
			return facade4invitus.ErrInviteIsRevoked
		case dbo4invitus.InviteStatusExpired:
			return facade4invitus.ErrInviteExpired
		}

		invitingSpaceID := invite.Data.SpaceID
		if request.ToSpaceID == invitingSpaceID {
			return fmt.Errorf("%w: toSpaceID is the same as the inviting space: %s",
				facade.ErrBadRequest, request.ToSpaceID)
		}

		// Determine the friendship role from the invite's Roles field.
		role := dbo4linkage.RelationshipRoleID(invite.Data.Roles[0])

		// 2. Load both linkage records before changing either one. Firestore
		// transactions require all reads to occur before all writes.
		invitingLinkage, err := loadSpaceFriendshipLinkage(ctx, tx, invitingSpaceID)
		if err != nil {
			return err
		}
		acceptingLinkage, err := loadSpaceFriendshipLinkage(ctx, tx, request.ToSpaceID)
		if err != nil {
			return err
		}

		// 3. Write the symmetric friendship edge on both sides.
		if err = addSpaceFriendshipLinkageTx(ctx, tx, now, uid, invitingLinkage, request.ToSpaceID, role); err != nil {
			return fmt.Errorf("failed to add friendship edge to space %s: %w", invitingSpaceID, err)
		}
		if err = addSpaceFriendshipLinkageTx(ctx, tx, now, uid, acceptingLinkage, invitingSpaceID, role); err != nil {
			return fmt.Errorf("failed to add friendship edge to space %s: %w", request.ToSpaceID, err)
		}

		// 4. Mark the invite as accepted (single-use).
		inviteUpdates := []update.Update{
			update.ByFieldName("status", dbo4invitus.InviteStatusAccepted),
			update.ByFieldName("claimed", now),
			update.ByFieldName("toUserID", uid),
		}
		if err = tx.Update(ctx, invite.Key, inviteUpdates); err != nil {
			return fmt.Errorf("failed to update invite record: %w", err)
		}

		response.InvitingSpaceID = invitingSpaceID
		response.ToSpaceID = request.ToSpaceID
		response.Role = role
		return nil
	})
	if err != nil {
		return AcceptFriendshipInviteResponse{}, err
	}
	return
}

type spaceFriendshipLinkage struct {
	spaceID coretypes.SpaceID
	key     *record.Key
	data    *dbo4linkage.WithRelatedAndIDs
	record  record.Record
}

func loadSpaceFriendshipLinkage(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID) (linkage spaceFriendshipLinkage, err error) {
	linkage.spaceID = spaceID
	linkage.key = dbo4spaceus.NewSpaceModuleKey(spaceID, const4linkage.ExtensionID)
	linkage.data = new(dbo4linkage.WithRelatedAndIDs)
	linkage.record = record.NewRecordWithData(linkage.key, linkage.data)
	if err = tx.Get(ctx, linkage.record); err != nil {
		if record.IsNotFound(err) {
			err = nil
		} else {
			err = fmt.Errorf("failed to get linkage record of space %s: %w", spaceID, err)
		}
	}
	return
}

func addSpaceFriendshipLinkageTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	now time.Time,
	userID string,
	linkage spaceFriendshipLinkage,
	relatedSpaceID coretypes.SpaceID,
	role dbo4linkage.RelationshipRoleID,
) error {
	command := dbo4linkage.RelationshipItemRolesCommand{
		ItemRef: newSpaceItemRef(relatedSpaceID),
		Add:     &dbo4linkage.RolesCommand{RolesOfItem: []dbo4linkage.RelationshipRoleID{role}},
	}
	updates, err := linkage.data.AddRelationshipAndID(now, userID, linkage.spaceID, command)
	if err != nil {
		return fmt.Errorf("failed to compute friendship edge updates: %w", err)
	}
	if err = linkage.data.Validate(); err != nil {
		return fmt.Errorf("linkage record prepared for writing is not valid: %w", err)
	}
	if linkage.record.Exists() {
		if len(updates) > 0 {
			return tx.Update(ctx, linkage.key, updates)
		}
		return nil
	}
	return tx.Insert(ctx, linkage.record)
}

// addSpaceFriendshipEdgeTx records a friendship relationship from spaceID to
// relatedSpaceID on the linkage extension record of spaceID, creating the
// record if it does not exist yet. No membership records are touched.
func addSpaceFriendshipEdgeTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	now time.Time,
	userID string,
	spaceID, relatedSpaceID coretypes.SpaceID,
	role dbo4linkage.RelationshipRoleID,
) error {
	linkage, err := loadSpaceFriendshipLinkage(ctx, tx, spaceID)
	if err != nil {
		return err
	}
	return addSpaceFriendshipLinkageTx(ctx, tx, now, userID, linkage, relatedSpaceID, role)
}

// isFriendshipInvite reports whether a mass invite was minted by
// CreateFriendshipInvite: bound to a space, not owned by a product, and
// carrying exactly one space friendship role.
func isFriendshipInvite(invite *dbo4invitus.InviteDbo) bool {
	return invite.TargetType == "" && invite.SpaceID != "" && len(invite.Roles) == 1 &&
		slices.Contains(friendshipRoles, dbo4linkage.RelationshipRoleID(invite.Roles[0]))
}
