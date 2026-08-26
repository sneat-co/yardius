package facade4yardius

import (
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/random"
)

// friendshipInviteIDLength matches the invite ID length used by
// facade4invitus (dal.RandomLength(6)).
const friendshipInviteIDLength = 6

// newFriendshipInvitePin returns a 4-digit invite pin, mirroring
// facade4invitus's randomPinCode. Overridable in tests.
var newFriendshipInvitePin = func() string { return random.Digits(4) }

// CreateFriendshipInviteRequest asks to create a shareable link-channel
// invite that lets another family space befriend the requesting space.
type CreateFriendshipInviteRequest struct {
	dto4spaceus.SpaceRequest

	// Role is the space↔space relationship role to establish on accept:
	// "friend" (default) or "neighbour".
	Role dbo4linkage.RelationshipRoleID `json:"role,omitempty"`

	// RemoteClient is optional info about the creator's client, stored on the
	// invite record.
	RemoteClient dbmodels.RemoteClientInfo `json:"remoteClient,omitzero"`
}

// Validate validates the request.
func (v CreateFriendshipInviteRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	return validateFriendshipRole(v.Role)
}

// CreateFriendshipInviteResponse returns what the frontend needs to compose
// the shareable link: the invite ID and its pin.
type CreateFriendshipInviteResponse struct {
	ID  string `json:"id"`
	Pin string `json:"pin"`
}

// CreateFriendshipInvite creates a `spaceFriendship` invitus invite for the
// requesting space (yardius/yardius-mvp#ac:befriend-two-spaces).
//
// Gates: the creator must be a member of the space (enforced by the
// membership-gated space worker before any write) AND an adult member (see
// requireAdultSpaceMember). The invite is a link-channel invite: claiming it
// establishes a NON-JOINING friendship edge — see AcceptFriendshipInvite.
func CreateFriendshipInvite(ctx facade.ContextWithUser, request CreateFriendshipInviteRequest) (response CreateFriendshipInviteResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	role := request.Role
	if role == "" {
		role = RelationshipRoleFriend
	}
	remoteClient := request.RemoteClient
	if remoteClient.HostOrApp == "" {
		remoteClient.HostOrApp = "yardius"
	}
	if remoteClient.RemoteAddr == "" {
		remoteClient.RemoteAddr = "unknown"
	}
	err = dal4spaceus.RunSpaceWorkerWithUserContext(ctx, request.SpaceID,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.SpaceWorkerParams) (err error) {
			// Loads the space record and rejects non-members with
			// facade.ErrUnauthorized before any write.
			if err = params.GetRecords(ctx, tx); err != nil {
				return err
			}
			uid := params.UserID()
			if err = requireAdultSpaceMember(ctx, tx, uid, request.SpaceID); err != nil {
				return err
			}

			// Family (and private) space titles are intentionally NOT copied
			// onto the invite record — same privacy rule as the platform's
			// createInviteToContactTx.
			spaceTitle := params.Space.Data.Title
			if t := params.Space.Data.Type; t == coretypes.SpaceTypeFamily || t == coretypes.SpaceTypePersonal {
				spaceTitle = ""
			}

			// Friendship invites are stored as "mass" type (link channel, no
			// specific recipient). InviteTypeSpaceFriendship (= "mass") is the
			// yardius-local alias; the intent is carried by SpaceID + Roles.
			inviteDbo := &dbo4invitus.InviteDbo{
				InviteBase: dbo4invitus.InviteBase{
					Type:    InviteTypeSpaceFriendship, // = "mass"
					Channel: "link",
					From: dbo4invitus.InviteFrom{
						InviteContact: dbo4invitus.InviteContact{UserID: uid},
					},
				},
				Status:     dbo4invitus.InviteStatusPending,
				Pin:        newFriendshipInvitePin(),
				SpaceID:    request.SpaceID,
				FromUserID: uid,
				// Roles holds the space↔space relationship role to establish on accept.
				Roles:     []string{role},
				CreatedAt: params.Started,
				Created:   dbmodels.CreatedInfo{Client: remoteClient},
				Space: &dbo4invitus.InviteSpace{
					Type:  params.Space.Data.Type,
					Title: spaceTitle,
				},
			}
			if err = inviteDbo.Validate(); err != nil {
				return fmt.Errorf("friendship invite record prepared for insert is not valid: %w", err)
			}
			var inviteKey *record.Key
			if inviteKey, err = record.NewKeyWithOptions(facade4invitus.InvitesCollection,
				dal.WithRandomStringID(dal.RandomLength(friendshipInviteIDLength))); err != nil {
				return err
			}
			if err = tx.Insert(ctx, record.NewRecordWithData(inviteKey, inviteDbo)); err != nil {
				return fmt.Errorf("failed to insert friendship invite record: %w", err)
			}
			response.ID = inviteKey.ID.(string)
			response.Pin = inviteDbo.Pin
			return nil
		})
	if err != nil {
		return CreateFriendshipInviteResponse{}, err
	}
	return
}
