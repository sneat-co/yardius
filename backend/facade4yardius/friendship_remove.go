package facade4yardius

import (
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/linkage/facade4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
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
			for _, side := range []struct {
				spaceID       coretypes.SpaceID
				friendSpaceID coretypes.SpaceID
			}{
				{spaceID: request.SpaceID, friendSpaceID: request.FriendSpaceID},
				{spaceID: request.FriendSpaceID, friendSpaceID: request.SpaceID},
			} {
				_, data, record := linkageEntry(side.spaceID)
				if err = tx.Get(ctx, record); err != nil {
					if dal.IsNotFound(err) {
						continue
					}
					return fmt.Errorf("failed to get linkage record of space %s: %w", side.spaceID, err)
				}
				if getFriendshipEdge(data, side.friendSpaceID) == nil {
					continue
				}
				// RemoveRelatedAndID mutates data in place (drops the related
				// item and recomputes relatedIDs); persist the whole mutated
				// record with Set — the record is held by this transaction, and
				// a full write behaves identically across DB adapters (the
				// field-path delete updates it also returns are not applied
				// uniformly by every adapter).
				updates := dbo4linkage.RemoveRelatedAndID(
					side.spaceID, &data.WithRelated, &data.WithRelatedIDs,
					facade4linkage.NewSpaceItemRef(side.friendSpaceID))
				if len(updates) == 0 {
					continue
				}
				if err = data.Validate(); err != nil {
					return fmt.Errorf("linkage record of space %s prepared for update is not valid: %w", side.spaceID, err)
				}
				if err = tx.Set(ctx, record); err != nil {
					return fmt.Errorf("failed to update linkage record of space %s: %w", side.spaceID, err)
				}
				removed = true
			}
			if !removed {
				return fmt.Errorf("%w: no friendship edge between spaces %s and %s",
					ErrFriendshipNotFound, request.SpaceID, request.FriendSpaceID)
			}

			// Settle the sharing state the edge enabled: auto-decline pending
			// requests/claims between the two spaces, in both directions, within
			// this same transaction. In-flight (approved/claimed) transactions
			// are not pending and are left untouched.
			declined := make(map[string]bool)
			if err = autoDeclinePendingBetween(ctx, tx, request.SpaceID, request.FriendSpaceID, params.Started, params.UserID(), declined); err != nil {
				return err
			}
			if err = autoDeclinePendingBetween(ctx, tx, request.FriendSpaceID, request.SpaceID, params.Started, params.UserID(), declined); err != nil {
				return err
			}
			return nil
		})
}
