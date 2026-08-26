package facade4yardius

import (
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/validation"
)

// RemoveFriendshipRequest asks to remove the friendship edge between the
// request's space and FriendSpaceID.
type RemoveFriendshipRequest struct {
	dto4spaceus.SpaceRequest

	// FriendSpaceID is the other side of the friendship edge to remove.
	FriendSpaceID coretypes.SpaceID `json:"friendSpaceID"`
}

// Validate validates the request.
func (v RemoveFriendshipRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if v.FriendSpaceID == "" {
		return validation.NewErrRequestIsMissingRequiredField("friendSpaceID")
	}
	if v.FriendSpaceID == v.SpaceID {
		return validation.NewErrBadRequestFieldValue("friendSpaceID", "same as spaceID")
	}
	return nil
}

// RemoveFriendship deletes the friendship edge between the request's space
// and FriendSpaceID on BOTH spaces' linkage records, in one transaction
// (yardius/yardius-mvp#ac:befriend-two-spaces). Either side may initiate the
// removal — the caller addresses their OWN space as request.SpaceID.
//
// Gates: the caller must be a member of request.SpaceID (membership-gated
// space worker) AND an adult member of it (requireAdultSpaceMember).
//
// Beyond deleting the edge, removal also settles the sharing state that the
// edge enabled, in the SAME transaction: every PENDING borrow request /
// give-away claim BETWEEN the two spaces (in either direction) is auto-declined
// (yardius/yardius-mvp#ac:friendship-removal-revokes-visibility). Transactions
// already at or past `approved`/`claimed` are not pending, so they are left to
// complete through their normal lifecycle
// (yardius/yardius-mvp#ac:removal-preserves-inflight-borrow). Friends-visibility
// of listings is revoked implicitly: the discovery endpoint re-checks friend
// edges live on every call, so once the edge is gone the ex-friend's
// Friends-visible listings stop being returned in either direction.
func RemoveFriendship(ctx facade.ContextWithUser, request RemoveFriendshipRequest) (err error) {
	if err = request.Validate(); err != nil {
		return
	}
	return dal4spaceus.RunSpaceWorkerWithUserContext(ctx, request.SpaceID,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.SpaceWorkerParams) (err error) {
			// Loads the space record and rejects non-members with
			// facade.ErrUnauthorized before any write.
			if err = params.GetRecords(ctx, tx); err != nil {
				return err
			}
			if err = requireAdultSpaceMember(ctx, tx, params.UserID(), request.SpaceID); err != nil {
				return err
			}

			// Load both sides of the edge. A missing linkage record means that
			// side has no edge; the removal still heals a one-sided edge.
			removed := false
			type pendingEdgeRemoval struct {
				spaceID coretypes.SpaceID
				record  record.Record
				data    *dbo4linkage.WithRelatedAndIDs
			}
			removals := make([]pendingEdgeRemoval, 0, 2)
			for _, side := range []struct {
				spaceID       coretypes.SpaceID
				friendSpaceID coretypes.SpaceID
			}{
				{spaceID: request.SpaceID, friendSpaceID: request.FriendSpaceID},
				{spaceID: request.FriendSpaceID, friendSpaceID: request.SpaceID},
			} {
				_, data, linkRecord := linkageEntry(side.spaceID)
				if err = tx.Get(ctx, linkRecord); err != nil {
					if record.IsNotFound(err) {
						continue
					}
					return fmt.Errorf("failed to get linkage record of space %s: %w", side.spaceID, err)
				}
				if getFriendshipEdge(data, side.friendSpaceID) == nil {
					continue
				}
				updates := dbo4linkage.RemoveRelatedAndID(
					side.spaceID, &data.WithRelated, &data.WithRelatedIDs,
					newSpaceItemRef(side.friendSpaceID))
				if len(updates) == 0 {
					continue
				}
				if err = data.Validate(); err != nil {
					return fmt.Errorf("linkage record of space %s prepared for update is not valid: %w", side.spaceID, err)
				}
				removals = append(removals, pendingEdgeRemoval{spaceID: side.spaceID, record: linkRecord, data: data})
				removed = true
			}
			if !removed {
				return fmt.Errorf("%w: no friendship edge between spaces %s and %s",
					ErrFriendshipNotFound, request.SpaceID, request.FriendSpaceID)
			}
			modules := make(map[coretypes.SpaceID]*dbo4yardius.YardiusSpaceDbo, 2)
			for _, spaceID := range []coretypes.SpaceID{request.SpaceID, request.FriendSpaceID} {
				moduleData := new(dbo4yardius.YardiusSpaceDbo)
				moduleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, dbo4yardius.ExtensionID)
				if err = tx.Get(ctx, record.NewRecordWithData(moduleKey, moduleData)); err != nil {
					if record.IsNotFound(err) {
						modules[spaceID] = nil
						continue
					}
					return fmt.Errorf("failed to get yardius module entry of space %s: %w", spaceID, err)
				}
				modules[spaceID] = moduleData
			}

			// Settle the sharing state the edge enabled: auto-decline pending
			// requests/claims between the two spaces, in both directions, within
			// this same transaction. In-flight (approved/claimed) transactions
			// are not pending and are left untouched.
			declined := make(map[string]bool)
			if err = autoDeclinePendingBetween(ctx, tx, request.SpaceID, request.FriendSpaceID, params.Started, params.UserID(), declined, modules); err != nil {
				return err
			}
			if err = autoDeclinePendingBetween(ctx, tx, request.FriendSpaceID, request.SpaceID, params.Started, params.UserID(), declined, modules); err != nil {
				return err
			}
			for _, removal := range removals {
				// All reads (including the pending-request sweep) have completed;
				// now persist the symmetric edge removals.
				if err = tx.Set(ctx, removal.record); err != nil {
					return fmt.Errorf("failed to update linkage record of space %s: %w", removal.spaceID, err)
				}
			}
			return nil
		})
}
