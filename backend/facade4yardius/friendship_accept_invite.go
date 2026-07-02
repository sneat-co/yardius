package facade4yardius

import (
	"fmt"

	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/validation"
)

// AcceptFriendshipInviteRequest asks to accept a `spaceFriendship` invite on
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

// AcceptFriendshipInvite accepts a `spaceFriendship` invite
// (yardius/yardius-mvp#ac:befriend-two-spaces). This is a NON-JOINING accept,
// delegated to the platform's facade4invitus.ClaimSpaceFriendshipInvite: on
// success a symmetric friendship edge exists between the inviting space and
// request.ToSpaceID (visible from both sides), the claimer is NOT added to
// the inviting space and nobody from the inviting space joins the claimer's
// space — no membership record is touched at all.
//
// Gates: yardius requires the claimer to be an ADULT member of the space they
// accept for (requireAdultSpaceMember); the platform claim re-checks plain
// membership inside its own transaction.
func AcceptFriendshipInvite(ctx facade.ContextWithUser, request AcceptFriendshipInviteRequest) (response AcceptFriendshipInviteResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	// The adult gate reads the claimer's user record outside the claim
	// transaction: member roles change rarely and the claim itself re-checks
	// membership transactionally.
	if err = requireAdultSpaceMember(ctx, nil, ctx.User().GetUserID(), request.ToSpaceID); err != nil {
		return
	}
	claimRequest := facade4invitus.ClaimSpaceFriendshipInviteRequest{
		ClaimInviteRequest: facade4invitus.ClaimInviteRequest{
			InviteRequest: facade4invitus.InviteRequest{
				InviteID: request.InviteID,
				Pin:      request.Pin,
			},
			Operation: facade4invitus.InviteClaimOperationAccept,
		},
		ToSpaceID: request.ToSpaceID,
	}
	claimed, err := facade4invitus.ClaimSpaceFriendshipInvite(ctx, claimRequest)
	if err != nil {
		return response, fmt.Errorf("failed to claim space friendship invite: %w", err)
	}
	response.InvitingSpaceID = claimed.Invite.Data.SpaceID
	response.ToSpaceID = request.ToSpaceID
	response.Role = dbo4linkage.RelationshipRoleFriend
	if roles := claimed.Invite.Data.Roles; len(roles) > 0 {
		response.Role = roles[0]
	}
	return response, nil
}
