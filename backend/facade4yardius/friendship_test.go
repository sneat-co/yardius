package facade4yardius

// Tests for the space friendship lifecycle
// (yardius/yardius-mvp#ac:befriend-two-spaces):
//
//	Given an adult member A of family Space X creates a friendship invite
//	link, and an adult member B of family Space Y opens it
//	When B accepts the invite
//	Then a `friend` edge exists between Space X and Space Y (visible from
//	both sides), and B is NOT a member of Space X, and no member of X
//	joined Space Y.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
	"github.com/strongo/validation"
)

const (
	// fsSpaceX is the inviting family Space (Space X of the AC).
	fsSpaceX = coretypes.SpaceID("familyx")
	// fsSpaceY is the accepting family Space (Space Y of the AC).
	fsSpaceY = coretypes.SpaceID("familyy")

	fsAdultA = "adult_a" // adult member of Space X
	fsAdultB = "adult_b" // adult member of Space Y
	fsChildB = "child_b" // NON-adult member of Space Y
	fsRandom = "random_user"
)

// fsMemberRoles returns member roles for a seeded user's space brief.
func fsMemberRoles(adult bool) []string {
	roles := []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor}
	if adult {
		roles = append(roles, const4contactus.SpaceMemberRoleAdult)
	}
	return roles
}

// seedFriendshipUser inserts a user record whose space briefs carry the given
// member roles — the record the adult-member gate reads.
func seedFriendshipUser(t *testing.T, db dal.DB, userID string, spaceRoles map[coretypes.SpaceID][]string) {
	t.Helper()
	user := dbo4userus.NewUserEntry(userID)
	user.Data.Type = "person"
	// sneat-ext-contracts/contactus v0.12.3 made ContactBase.Status required
	// (was unvalidated in the old ext-contactus/backend v0.1.2 lineage).
	user.Data.Status = dbmodels.StatusActive
	user.Data.Gender = "unknown"
	user.Data.AgeGroup = "unknown"
	user.Data.CountryID = with.UnknownCountryID
	user.Data.Names = &person.NameFields{FirstName: "Test", LastName: userID}
	// sneat-core-modules v0.65.13's UserDbo.Validate() now requires Created
	// (dbmodels.CreatedInfo.Client.HostOrApp); values match the canonical
	// fixture in core-modules' own userus/dbo4userus/test_user_dto.go.
	user.Data.Created = dbmodels.CreatedInfo{
		Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"},
	}
	user.Data.Spaces = make(map[string]*dbo4userus.UserSpaceBrief, len(spaceRoles))
	for spaceID, roles := range spaceRoles {
		user.Data.Spaces[string(spaceID)] = &dbo4userus.UserSpaceBrief{
			SpaceBrief: dbo4spaceus.SpaceBrief{
				Type:              coretypes.SpaceTypeFamily,
				OptionalCountryID: with.OptionalCountryID{CountryID: with.UnknownCountryID},
			},
			// sneat-core-modules v0.65.13 requires UserSpaceBrief.UserContactID
			// (unvalidated in the old core-modules v0.53.3 lineage this test
			// fixture was written against).
			UserContactID: userID,
			Roles:         roles,
		}
		user.Data.SpaceIDs = append(user.Data.SpaceIDs, string(spaceID))
	}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, user.Record)
	}); err != nil {
		t.Fatalf("failed to seed user %q: %v", userID, err)
	}
}

// newFriendshipTestDB seeds the AC fixture: family Space X with adult A,
// family Space Y with adult B and non-adult child B, plus a user that is a
// member of no space. The memory DB is wrapped in the path-aware decorator
// (see friendship_pathdb_test.go) because these are two-space tests.
func newFriendshipTestDB(t *testing.T) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	seedSpace(t, db, fsSpaceX, fsAdultA)
	seedSpace(t, db, fsSpaceY, fsAdultB, fsChildB)
	seedFriendshipUser(t, db, fsAdultA, map[coretypes.SpaceID][]string{fsSpaceX: fsMemberRoles(true)})
	seedFriendshipUser(t, db, fsAdultB, map[coretypes.SpaceID][]string{fsSpaceY: fsMemberRoles(true)})
	seedFriendshipUser(t, db, fsChildB, map[coretypes.SpaceID][]string{fsSpaceY: fsMemberRoles(false)})
	seedFriendshipUser(t, db, fsRandom, map[coretypes.SpaceID][]string{})
	return facade.WithSneatDB(context.Background(), db), db
}

// mustCreateFriendshipInvite creates a friendship invite for Space X as adult A.
func mustCreateFriendshipInvite(t *testing.T, ctx context.Context, spaceID coretypes.SpaceID, asUser string) CreateFriendshipInviteResponse {
	t.Helper()
	response, err := CreateFriendshipInvite(userCtx(ctx, asUser), CreateFriendshipInviteRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: spaceID},
	})
	if err != nil {
		t.Fatalf("CreateFriendshipInvite() error: %v", err)
	}
	return response
}

// mustBefriendXY establishes the X↔Y friendship via the full invite→accept flow.
func mustBefriendXY(t *testing.T, ctx context.Context) {
	t.Helper()
	invite := mustCreateFriendshipInvite(t, ctx, fsSpaceX, fsAdultA)
	if _, err := AcceptFriendshipInvite(userCtx(ctx, fsAdultB), AcceptFriendshipInviteRequest{
		InviteID:  invite.ID,
		Pin:       invite.Pin,
		ToSpaceID: fsSpaceY,
	}); err != nil {
		t.Fatalf("AcceptFriendshipInvite() error: %v", err)
	}
}

// readFriendshipEdge loads a space's linkage record and returns the related
// item of the edge to friendSpaceID (nil when there is no friendship edge).
func readFriendshipEdge(t *testing.T, db dal.DB, spaceID, friendSpaceID coretypes.SpaceID) *dbo4linkage.RelatedItem {
	t.Helper()
	_, data, record := readLinkage(t, db, spaceID)
	if record == nil {
		return nil
	}
	return getFriendshipEdge(data, friendSpaceID)
}

// readLinkage loads a space's linkage record; record is nil when it does not exist.
func readLinkage(t *testing.T, db dal.DB, spaceID coretypes.SpaceID) (*record.Key, *dbo4linkage.WithRelatedAndIDs, record.Record) {
	t.Helper()
	key, data, linkRecord := linkageEntry(spaceID)
	if err := db.Get(context.Background(), linkRecord); err != nil {
		if record.IsNotFound(err) {
			return key, nil, nil
		}
		t.Fatalf("failed to read linkage record of space %q: %v", spaceID, err)
	}
	return key, data, linkRecord
}

// readSpaceUserIDs reads the UserIDs of a space record.
func readSpaceUserIDs(t *testing.T, db dal.DB, spaceID coretypes.SpaceID) []string {
	t.Helper()
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	if err := db.Get(context.Background(), space.Record); err != nil {
		t.Fatalf("failed to read space record %q: %v", spaceID, err)
	}
	return space.Data.UserIDs
}

// readUserSpaceIDs reads the space IDs of a user record.
func readUserSpaceIDs(t *testing.T, db dal.DB, userID string) []string {
	t.Helper()
	user := dbo4userus.NewUserEntry(userID)
	if err := db.Get(context.Background(), user.Record); err != nil {
		t.Fatalf("failed to read user record %q: %v", userID, err)
	}
	var spaceIDs []string
	for spaceID := range user.Data.Spaces {
		spaceIDs = append(spaceIDs, spaceID)
	}
	slices.Sort(spaceIDs)
	return spaceIDs
}

// countFriendshipInvites counts invite records under any parent: the memory
// adapter treats a root collection ref as a collection group, so this sees
// both ext/invitus/invites and the old root invites path.
func countFriendshipInvites(t *testing.T, db dal.DB) int {
	t.Helper()
	q := dal.From(dal.NewRootCollectionRef(facade4invitus.InvitesCollection, "")).NewQuery().
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(facade4invitus.NewInviteKeyWithoutID(), new(dbo4invitus.InviteDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(context.Background(), q, db)
	if err != nil {
		t.Fatalf("failed to count invites: %v", err)
	}
	return len(records)
}

func TestCreateFriendshipInvite(t *testing.T) {
	t.Run("adult_member_creates_link_invite", func(t *testing.T) {
		ctx, db := newFriendshipTestDB(t)
		response, err := CreateFriendshipInvite(userCtx(ctx, fsAdultA), CreateFriendshipInviteRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		})
		if err != nil {
			t.Fatalf("CreateFriendshipInvite() error: %v", err)
		}
		if len(response.ID) != friendshipInviteIDLength {
			t.Errorf("invite ID length = %d, want %d (%q)", len(response.ID), friendshipInviteIDLength, response.ID)
		}
		if len(response.Pin) != 4 {
			t.Errorf("pin length = %d, want 4 (%q)", len(response.Pin), response.Pin)
		}
		invite := facade4invitus.NewInviteEntry(response.ID)
		if err = db.Get(context.Background(), invite.Record); err != nil {
			t.Fatalf("failed to read created invite: %v", err)
		}
		if invite.Data.Type != InviteTypeSpaceFriendship {
			t.Errorf("invite type = %q, want %q", invite.Data.Type, InviteTypeSpaceFriendship)
		}
		// Exactly one record, at ext/invitus/invites: nothing at the old root path.
		if n := countFriendshipInvites(t, db); n != 1 {
			t.Errorf("invite records = %d, want 1", n)
		}
		if invite.Data.SpaceID != fsSpaceX {
			t.Errorf("invite spaceID = %q, want %q", invite.Data.SpaceID, fsSpaceX)
		}
		if invite.Data.Status != dbo4invitus.InviteStatusPending {
			t.Errorf("invite status = %q, want %q", invite.Data.Status, dbo4invitus.InviteStatusPending)
		}
		if invite.Data.FromUserID != fsAdultA {
			t.Errorf("invite fromUserID = %q, want %q", invite.Data.FromUserID, fsAdultA)
		}
		if want := []string{RelationshipRoleFriend}; !slices.Equal(invite.Data.Roles, want) {
			t.Errorf("invite roles = %v, want %v", invite.Data.Roles, want)
		}
		if invite.Data.Pin != response.Pin {
			t.Errorf("invite pin = %q, want %q", invite.Data.Pin, response.Pin)
		}
		// The family space title must NOT leak onto the invite.
		if invite.Data.Space == nil || invite.Data.Space.Title != "" {
			t.Errorf("invite space brief = %+v, want family brief without title", invite.Data.Space)
		}
	})

	t.Run("neighbour_role", func(t *testing.T) {
		ctx, db := newFriendshipTestDB(t)
		response, err := CreateFriendshipInvite(userCtx(ctx, fsAdultA), CreateFriendshipInviteRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
			Role:         RelationshipRoleNeighbour,
		})
		if err != nil {
			t.Fatalf("CreateFriendshipInvite() error: %v", err)
		}
		invite := facade4invitus.NewInviteEntry(response.ID)
		if err = db.Get(context.Background(), invite.Record); err != nil {
			t.Fatalf("failed to read created invite: %v", err)
		}
		if want := []string{RelationshipRoleNeighbour}; !slices.Equal(invite.Data.Roles, want) {
			t.Errorf("invite roles = %v, want %v", invite.Data.Roles, want)
		}
	})

	t.Run("rejections", func(t *testing.T) {
		tests := []struct {
			name    string
			asUser  string
			request CreateFriendshipInviteRequest
			wantErr error // nil = any error
		}{
			{
				name:    "non_adult_member",
				asUser:  fsChildB,
				request: CreateFriendshipInviteRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceY}},
				wantErr: ErrNotAdultMember,
			},
			{
				name:    "non_member",
				asUser:  fsRandom,
				request: CreateFriendshipInviteRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX}},
				wantErr: facade.ErrUnauthorized,
			},
			{
				name:    "adult_of_another_space",
				asUser:  fsAdultB,
				request: CreateFriendshipInviteRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX}},
				wantErr: facade.ErrUnauthorized,
			},
			{
				name:    "missing_space_id",
				asUser:  fsAdultA,
				request: CreateFriendshipInviteRequest{},
			},
			{
				name:   "unsupported_role",
				asUser: fsAdultA,
				request: CreateFriendshipInviteRequest{
					SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
					Role:         "bff",
				},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx, db := newFriendshipTestDB(t)
				_, err := CreateFriendshipInvite(userCtx(ctx, tt.asUser), tt.request)
				if err == nil {
					t.Fatal("CreateFriendshipInvite() expected an error")
				}
				if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
					t.Errorf("CreateFriendshipInvite() error = %v, want %v", err, tt.wantErr)
				}
				if n := countFriendshipInvites(t, db); n != 0 {
					t.Errorf("invites created by a rejected request: %d, want 0", n)
				}
			})
		}
	})
}

// TestAcceptFriendshipInvite_BefriendTwoSpaces verifies the acceptance
// criterion yardius/yardius-mvp#ac:befriend-two-spaces end to end.
func TestAcceptFriendshipInvite_BefriendTwoSpaces(t *testing.T) {
	ctx, db := newFriendshipTestDB(t)

	// Given an adult member A of family Space X creates a friendship invite link
	invite := mustCreateFriendshipInvite(t, ctx, fsSpaceX, fsAdultA)

	// ...and an adult member B of family Space Y opens it. When B accepts:
	response, err := AcceptFriendshipInvite(userCtx(ctx, fsAdultB), AcceptFriendshipInviteRequest{
		InviteID:  invite.ID,
		Pin:       invite.Pin,
		ToSpaceID: fsSpaceY,
	})
	if err != nil {
		t.Fatalf("AcceptFriendshipInvite() error: %v", err)
	}
	if response.InvitingSpaceID != fsSpaceX || response.ToSpaceID != fsSpaceY {
		t.Errorf("response spaces = (%q, %q), want (%q, %q)",
			response.InvitingSpaceID, response.ToSpaceID, fsSpaceX, fsSpaceY)
	}
	if response.Role != RelationshipRoleFriend {
		t.Errorf("response role = %q, want %q", response.Role, RelationshipRoleFriend)
	}

	// Then a `friend` edge exists between Space X and Space Y (visible from
	// both sides — checked on the raw linkage records here; via the
	// ListFriendSpaces API in TestListFriendSpaces).
	for _, edge := range []struct{ from, to coretypes.SpaceID }{
		{fsSpaceX, fsSpaceY},
		{fsSpaceY, fsSpaceX},
	} {
		item := readFriendshipEdge(t, db, edge.from, edge.to)
		if item == nil {
			t.Fatalf("expected a friendship edge from %q to %q", edge.from, edge.to)
		}
		if _, ok := item.RolesOfItem[RelationshipRoleFriend]; !ok {
			t.Errorf("edge %q→%q rolesOfItem = %v, want to contain %q",
				edge.from, edge.to, item.RolesOfItem, RelationshipRoleFriend)
		}
	}

	// ...and B is NOT a member of Space X:
	if userIDs := readSpaceUserIDs(t, db, fsSpaceX); !slices.Equal(userIDs, []string{fsAdultA}) {
		t.Errorf("space X userIDs = %v, want [%s] only", userIDs, fsAdultA)
	}
	if spaceIDs := readUserSpaceIDs(t, db, fsAdultB); !slices.Equal(spaceIDs, []string{string(fsSpaceY)}) {
		t.Errorf("user B spaces = %v, want [%s] only", spaceIDs, fsSpaceY)
	}

	// ...and no member of X joined Space Y:
	if userIDs := readSpaceUserIDs(t, db, fsSpaceY); !slices.Equal(userIDs, []string{fsAdultB, fsChildB}) {
		t.Errorf("space Y userIDs = %v, want [%s %s] only", userIDs, fsAdultB, fsChildB)
	}
	if spaceIDs := readUserSpaceIDs(t, db, fsAdultA); !slices.Equal(spaceIDs, []string{string(fsSpaceX)}) {
		t.Errorf("user A spaces = %v, want [%s] only", spaceIDs, fsSpaceX)
	}

	// The invite is single-use: it is now accepted and can not be claimed again.
	if _, err = AcceptFriendshipInvite(userCtx(ctx, fsAdultB), AcceptFriendshipInviteRequest{
		InviteID:  invite.ID,
		Pin:       invite.Pin,
		ToSpaceID: fsSpaceY,
	}); !errors.Is(err, facade4invitus.ErrInviteAlreadyAccepted) {
		t.Errorf("accepting an already accepted invite: error = %v, want %v", err, facade4invitus.ErrInviteAlreadyAccepted)
	}
}

func TestAcceptFriendshipInvite_Rejections(t *testing.T) {
	newInvite := func(t *testing.T, ctx context.Context) CreateFriendshipInviteResponse {
		return mustCreateFriendshipInvite(t, ctx, fsSpaceX, fsAdultA)
	}
	tests := []struct {
		name    string
		asUser  string
		request func(invite CreateFriendshipInviteResponse) AcceptFriendshipInviteRequest
		wantErr error                // checked with errors.Is unless nil
		check   func(err error) bool // extra check for an error with no sentinel
	}{
		{
			name:   "non_adult_claimer",
			asUser: fsChildB,
			request: func(invite CreateFriendshipInviteResponse) AcceptFriendshipInviteRequest {
				return AcceptFriendshipInviteRequest{InviteID: invite.ID, Pin: invite.Pin, ToSpaceID: fsSpaceY}
			},
			wantErr: ErrNotAdultMember,
		},
		{
			name:   "claimer_not_member_of_accepting_space",
			asUser: fsRandom,
			request: func(invite CreateFriendshipInviteResponse) AcceptFriendshipInviteRequest {
				return AcceptFriendshipInviteRequest{InviteID: invite.ID, Pin: invite.Pin, ToSpaceID: fsSpaceY}
			},
			wantErr: facade.ErrUnauthorized,
		},
		{
			name:   "wrong_pin",
			asUser: fsAdultB,
			request: func(invite CreateFriendshipInviteResponse) AcceptFriendshipInviteRequest {
				return AcceptFriendshipInviteRequest{InviteID: invite.ID, Pin: wrongPin(invite.Pin), ToSpaceID: fsSpaceY}
			},
			wantErr: facade4invitus.ErrInvitePinDoesNotMatch,
		},
		{
			name:   "accepting_for_the_inviting_space",
			asUser: fsAdultA,
			request: func(invite CreateFriendshipInviteResponse) AcceptFriendshipInviteRequest {
				return AcceptFriendshipInviteRequest{InviteID: invite.ID, Pin: invite.Pin, ToSpaceID: fsSpaceX}
			},
			wantErr: facade.ErrBadRequest,
			check: func(err error) bool {
				return strings.Contains(err.Error(), "same as the inviting space")
			},
		},
		{
			name:   "missing_to_space_id",
			asUser: fsAdultB,
			request: func(invite CreateFriendshipInviteResponse) AcceptFriendshipInviteRequest {
				return AcceptFriendshipInviteRequest{InviteID: invite.ID, Pin: invite.Pin}
			},
			check: func(err error) bool {
				return validation.IsBadRequestError(err) && strings.Contains(err.Error(), "toSpaceID")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, db := newFriendshipTestDB(t)
			invite := newInvite(t, ctx)
			if _, err := AcceptFriendshipInvite(userCtx(ctx, tt.asUser), tt.request(invite)); err == nil {
				t.Fatal("AcceptFriendshipInvite() expected an error")
			} else if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("AcceptFriendshipInvite() error = %v, want %v", err, tt.wantErr)
			} else if tt.check != nil && !tt.check(err) {
				t.Errorf("AcceptFriendshipInvite() error = %v, failed the case's check", err)
			}
			// A failed accept must not leave any friendship edge behind.
			if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) != nil || readFriendshipEdge(t, db, fsSpaceY, fsSpaceX) != nil {
				t.Error("failed accept left a friendship edge behind")
			}
		})
	}
}

func TestListFriendSpaces(t *testing.T) {
	t.Run("empty_before_accept", func(t *testing.T) {
		ctx, _ := newFriendshipTestDB(t)
		response, err := ListFriendSpaces(userCtx(ctx, fsAdultA), ListFriendSpacesRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		})
		if err != nil {
			t.Fatalf("ListFriendSpaces() error: %v", err)
		}
		if len(response.FriendSpaces) != 0 {
			t.Errorf("friend spaces = %v, want none", response.FriendSpaces)
		}
	})

	t.Run("visible_from_both_sides_after_accept", func(t *testing.T) {
		ctx, _ := newFriendshipTestDB(t)
		mustBefriendXY(t, ctx)
		for _, side := range []struct {
			asUser        string
			spaceID       coretypes.SpaceID
			friendSpaceID coretypes.SpaceID
		}{
			{fsAdultA, fsSpaceX, fsSpaceY},
			{fsAdultB, fsSpaceY, fsSpaceX},
			{fsChildB, fsSpaceY, fsSpaceX}, // any member may read the list
		} {
			response, err := ListFriendSpaces(userCtx(ctx, side.asUser), ListFriendSpacesRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: side.spaceID},
			})
			if err != nil {
				t.Fatalf("ListFriendSpaces(%s as %s) error: %v", side.spaceID, side.asUser, err)
			}
			if len(response.FriendSpaces) != 1 {
				t.Fatalf("ListFriendSpaces(%s) = %+v, want exactly 1 friend", side.spaceID, response.FriendSpaces)
			}
			friend := response.FriendSpaces[0]
			if friend.ID != side.friendSpaceID {
				t.Errorf("friend of %s = %q, want %q", side.spaceID, friend.ID, side.friendSpaceID)
			}
			if want := []dbo4linkage.RelationshipRoleID{RelationshipRoleFriend}; !slices.Equal(friend.Roles, want) {
				t.Errorf("friend roles = %v, want %v", friend.Roles, want)
			}
		}
	})

	t.Run("non_member_is_rejected", func(t *testing.T) {
		ctx, _ := newFriendshipTestDB(t)
		mustBefriendXY(t, ctx)
		if _, err := ListFriendSpaces(userCtx(ctx, fsRandom), ListFriendSpacesRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		}); !errors.Is(err, facade.ErrUnauthorized) {
			t.Errorf("ListFriendSpaces() error = %v, want %v", err, facade.ErrUnauthorized)
		}
	})
}

func TestRemoveFriendship(t *testing.T) {
	assertNoEdge := func(t *testing.T, db dal.DB) {
		t.Helper()
		if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) != nil {
			t.Error("edge X→Y still present after removal")
		}
		if readFriendshipEdge(t, db, fsSpaceY, fsSpaceX) != nil {
			t.Error("edge Y→X still present after removal")
		}
	}

	t.Run("adult_of_either_side_removes_edge_on_both_spaces", func(t *testing.T) {
		sides := []struct {
			name          string
			asUser        string
			spaceID       coretypes.SpaceID
			friendSpaceID coretypes.SpaceID
		}{
			{"inviting_side", fsAdultA, fsSpaceX, fsSpaceY},
			{"accepting_side", fsAdultB, fsSpaceY, fsSpaceX},
		}
		for _, side := range sides {
			t.Run(side.name, func(t *testing.T) {
				ctx, db := newFriendshipTestDB(t)
				mustBefriendXY(t, ctx)
				if err := RemoveFriendship(userCtx(ctx, side.asUser), RemoveFriendshipRequest{
					SpaceRequest:  dto4spaceus.SpaceRequest{SpaceID: side.spaceID},
					FriendSpaceID: side.friendSpaceID,
				}); err != nil {
					t.Fatalf("RemoveFriendship() error: %v", err)
				}
				assertNoEdge(t, db)
				// The removed friend disappears from both friends lists.
				for _, list := range []struct {
					asUser  string
					spaceID coretypes.SpaceID
				}{{fsAdultA, fsSpaceX}, {fsAdultB, fsSpaceY}} {
					response, err := ListFriendSpaces(userCtx(ctx, list.asUser), ListFriendSpacesRequest{
						SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: list.spaceID},
					})
					if err != nil {
						t.Fatalf("ListFriendSpaces(%s) error: %v", list.spaceID, err)
					}
					if len(response.FriendSpaces) != 0 {
						t.Errorf("ListFriendSpaces(%s) = %+v, want none", list.spaceID, response.FriendSpaces)
					}
				}
			})
		}
	})

	t.Run("rejections", func(t *testing.T) {
		tests := []struct {
			name     string
			asUser   string
			request  RemoveFriendshipRequest
			wantErr  error // nil = any error
			befriend bool
		}{
			{
				name:     "non_adult_member",
				asUser:   fsChildB,
				request:  RemoveFriendshipRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceY}, FriendSpaceID: fsSpaceX},
				wantErr:  ErrNotAdultMember,
				befriend: true,
			},
			{
				name:     "non_member",
				asUser:   fsRandom,
				request:  RemoveFriendshipRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX}, FriendSpaceID: fsSpaceY},
				wantErr:  facade.ErrUnauthorized,
				befriend: true,
			},
			{
				name:    "no_friendship_edge",
				asUser:  fsAdultA,
				request: RemoveFriendshipRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX}, FriendSpaceID: fsSpaceY},
				wantErr: ErrFriendshipNotFound,
			},
			{
				name:    "same_space",
				asUser:  fsAdultA,
				request: RemoveFriendshipRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX}, FriendSpaceID: fsSpaceX},
			},
			{
				name:    "missing_friend_space_id",
				asUser:  fsAdultA,
				request: RemoveFriendshipRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: fsSpaceX}},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx, db := newFriendshipTestDB(t)
				if tt.befriend {
					mustBefriendXY(t, ctx)
				}
				err := RemoveFriendship(userCtx(ctx, tt.asUser), tt.request)
				if err == nil {
					t.Fatal("RemoveFriendship() expected an error")
				}
				if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
					t.Errorf("RemoveFriendship() error = %v, want %v", err, tt.wantErr)
				}
				if tt.befriend {
					// The edge must survive a rejected removal — on both sides.
					if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) == nil || readFriendshipEdge(t, db, fsSpaceY, fsSpaceX) == nil {
						t.Error("rejected removal deleted the friendship edge")
					}
				}
			})
		}
	})
}

// TestFriendshipRoundTrip re-establishes a friendship after removal — the
// invite→accept→remove→invite→accept lifecycle.
func TestFriendshipRoundTrip(t *testing.T) {
	ctx, db := newFriendshipTestDB(t)
	mustBefriendXY(t, ctx)
	if err := RemoveFriendship(userCtx(ctx, fsAdultA), RemoveFriendshipRequest{
		SpaceRequest:  dto4spaceus.SpaceRequest{SpaceID: fsSpaceX},
		FriendSpaceID: fsSpaceY,
	}); err != nil {
		t.Fatalf("RemoveFriendship() error: %v", err)
	}
	mustBefriendXY(t, ctx) // a fresh invite is required: invites are single-use
	if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) == nil || readFriendshipEdge(t, db, fsSpaceY, fsSpaceX) == nil {
		t.Error("friendship not re-established after removal")
	}
}

// wrongPin returns a 4-digit pin that differs from pin.
func wrongPin(pin string) string {
	if pin == "0000" {
		return "1111"
	}
	return "0000"
}

// TestAcceptFriendshipInvite_StoredInviteRejections covers invites that a
// friendship link must not accept. ext/invitus/invites is shared with
// platform and product-owned invites, and the platform can revoke invites.
func TestAcceptFriendshipInvite_StoredInviteRejections(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(invite *dbo4invitus.InviteDbo)
		wantErr error
	}{
		{name: "platform_space_invite_role", mutate: func(i *dbo4invitus.InviteDbo) { i.Roles = []string{"contributor"} }, wantErr: facade.ErrBadRequest},
		{name: "personal_target", mutate: func(i *dbo4invitus.InviteDbo) { i.TargetType, i.TargetIDs = "user", []string{"x"} }, wantErr: facade.ErrBadRequest},
		{name: "personal_type", mutate: makePersonal, wantErr: facade.ErrBadRequest},
		{name: "two_roles", mutate: func(i *dbo4invitus.InviteDbo) { i.Roles = []string{RelationshipRoleFriend, RelationshipRoleNeighbour} }, wantErr: facade.ErrBadRequest},
		{name: "revoked", mutate: func(i *dbo4invitus.InviteDbo) { i.Status = dbo4invitus.InviteStatusRevoked }, wantErr: facade4invitus.ErrInviteIsRevoked},
		{name: "expired_status", mutate: func(i *dbo4invitus.InviteDbo) { i.Status = dbo4invitus.InviteStatusExpired }, wantErr: facade4invitus.ErrInviteExpired},
		{name: "expired_time", mutate: func(i *dbo4invitus.InviteDbo) { i.Expires = time.Now().Add(-time.Minute) }, wantErr: facade4invitus.ErrInviteExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, db := newFriendshipTestDB(t)
			created := mustCreateFriendshipInvite(t, ctx, fsSpaceX, fsAdultA)
			invite := facade4invitus.NewInviteEntry(created.ID)
			if err := db.Get(ctx, invite.Record); err != nil {
				t.Fatal(err)
			}
			tt.mutate(invite.Data)
			if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Set(ctx, invite.Record)
			}); err != nil {
				t.Fatal(err)
			}
			_, err := AcceptFriendshipInvite(userCtx(ctx, fsAdultB), AcceptFriendshipInviteRequest{
				InviteID: created.ID, Pin: created.Pin, ToSpaceID: fsSpaceY,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("AcceptFriendshipInvite() error = %v, want %v", err, tt.wantErr)
			}
			if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) != nil || readFriendshipEdge(t, db, fsSpaceY, fsSpaceX) != nil {
				t.Error("rejected accept left a friendship edge behind")
			}
		})
	}
	t.Run("unknown_invite", func(t *testing.T) {
		ctx, db := newFriendshipTestDB(t)
		_, err := AcceptFriendshipInvite(userCtx(ctx, fsAdultB), AcceptFriendshipInviteRequest{
			InviteID: "nosuch", Pin: "1234", ToSpaceID: fsSpaceY,
		})
		if !record.IsNotFound(err) {
			t.Fatalf("AcceptFriendshipInvite() error = %v, want not found", err)
		}
		if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) != nil {
			t.Error("rejected accept left a friendship edge behind")
		}
	})
}

// A mass invite with a friendship role can be stored through the platform's
// create_mass_invite endpoint by any member, so accept re-checks its sender.
func TestAcceptFriendshipInvite_SenderMustBeAdultMember(t *testing.T) {
	for _, sender := range []string{fsChildB, fsRandom} {
		t.Run(sender, func(t *testing.T) {
			ctx, db := newFriendshipTestDB(t)
			created := mustCreateFriendshipInvite(t, ctx, fsSpaceX, fsAdultA)
			invite := facade4invitus.NewInviteEntry(created.ID)
			if err := db.Get(ctx, invite.Record); err != nil {
				t.Fatal(err)
			}
			// Re-home the invite as if `sender` had minted it for Space Y.
			invite.Data.SpaceID = fsSpaceY
			invite.Data.FromUserID = sender
			invite.Data.From.UserID = sender
			if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Set(ctx, invite.Record)
			}); err != nil {
				t.Fatal(err)
			}
			_, err := AcceptFriendshipInvite(userCtx(ctx, fsAdultA), AcceptFriendshipInviteRequest{
				InviteID: created.ID, Pin: created.Pin, ToSpaceID: fsSpaceX,
			})
			if !errors.Is(err, facade.ErrBadRequest) || !strings.Contains(err.Error(), "sender is not an adult member") {
				t.Fatalf("AcceptFriendshipInvite() error = %v, want the sender check to reject it", err)
			}
			if strings.Contains(err.Error(), sender) {
				t.Errorf("error %q reveals the sender's user ID", err)
			}
			if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) != nil || readFriendshipEdge(t, db, fsSpaceY, fsSpaceX) != nil {
				t.Error("rejected accept left a friendship edge behind")
			}
		})
	}
	t.Run("adult_sender_of_space_y_is_accepted", func(t *testing.T) {
		ctx, db := newFriendshipTestDB(t)
		created := mustCreateFriendshipInvite(t, ctx, fsSpaceY, fsAdultB)
		if _, err := AcceptFriendshipInvite(userCtx(ctx, fsAdultA), AcceptFriendshipInviteRequest{
			InviteID: created.ID, Pin: created.Pin, ToSpaceID: fsSpaceX,
		}); err != nil {
			t.Fatalf("AcceptFriendshipInvite() error = %v", err)
		}
		if readFriendshipEdge(t, db, fsSpaceX, fsSpaceY) == nil {
			t.Error("accepted invite did not write the friendship edge")
		}
	})
}

// The pin is compared before anything else about the invite.
func TestAcceptFriendshipInvite_WrongPinRevealsNothing(t *testing.T) {
	ctx, db := newFriendshipTestDB(t)
	created := mustCreateFriendshipInvite(t, ctx, fsSpaceX, fsAdultA)
	invite := facade4invitus.NewInviteEntry(created.ID)
	if err := db.Get(ctx, invite.Record); err != nil {
		t.Fatal(err)
	}
	makePersonal(invite.Data) // not a friendship invite: the type check would reject it
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, invite.Record)
	}); err != nil {
		t.Fatal(err)
	}
	_, err := AcceptFriendshipInvite(userCtx(ctx, fsAdultB), AcceptFriendshipInviteRequest{
		InviteID: created.ID, Pin: wrongPin(created.Pin), ToSpaceID: fsSpaceY,
	})
	if !errors.Is(err, facade4invitus.ErrInvitePinDoesNotMatch) {
		t.Fatalf("AcceptFriendshipInvite() error = %v, want %v", err, facade4invitus.ErrInvitePinDoesNotMatch)
	}
}

// makePersonal turns a stored invite into a personal invite to one recipient.
func makePersonal(invite *dbo4invitus.InviteDbo) {
	invite.Type = "personal"
	invite.To = &dbo4invitus.InviteTo{InviteContact: dbo4invitus.InviteContact{Channel: "email", Address: "friend@example.com", Title: "Friend"}}
	invite.ToSpaceContactID = "friend_contact"
	invite.Address = "friend@example.com"
}
