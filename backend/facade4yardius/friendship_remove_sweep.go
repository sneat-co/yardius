package facade4yardius

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// autoDeclinePendingBetween declines every PENDING borrow request / give-away
// claim on ownerSpaceID's open listings that was made from requesterSpaceID,
// and returns any borrow listing thereby left with no pending requests to
// `available`. It is the transaction-layer half of friendship removal
// (yardius/yardius-mvp#ac:friendship-removal-revokes-visibility): once the
// friend edge is gone, requests/claims that were only possible because of that
// edge must not linger as actionable.
//
// Requests at or past `approved` (an in-flight borrow) and already-selected
// give-away claims are NOT pending, so they are left untouched — a transaction
// that has progressed beyond the pending stage stays completable through its
// normal lifecycle (yardius/yardius-mvp#ac:removal-preserves-inflight-borrow).
//
// declined is a shared set of already-handled request IDs (request IDs are
// globally unique) so a request is declined at most once across both removal
// directions.
//
// NOTE (test harness): the dalgo in-memory adapter keys request records by the
// leaf collection name only, so listAllRequests leaks across listings there.
// The RequesterSpaceID filter + the globally-unique `declined` guard keep the
// END STATE correct (only the unfriended space's pending requests move to
// declined, each once), and the removal tests use a single listing-with-requests
// per case — matching the request-test convention — so no leaked request is
// ever attributed to the wrong listing. Production (Firestore) keys by full
// path, so the scan is exactly per-listing.
func autoDeclinePendingBetween(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	ownerSpaceID, requesterSpaceID coretypes.SpaceID,
	at time.Time,
	actingUserID string,
	declined map[string]bool,
	modules map[coretypes.SpaceID]*dbo4yardius.YardiusSpaceDbo,
) error {
	moduleData, loaded := modules[ownerSpaceID]
	if loaded && moduleData == nil {
		return nil // Preloaded absence: this space has no yardius module.
	}
	if !loaded {
		moduleData = new(dbo4yardius.YardiusSpaceDbo)
		moduleKey := dbo4spaceus.NewSpaceModuleKey(ownerSpaceID, dbo4yardius.ExtensionID)
		if err := tx.Get(ctx, record.NewRecordWithData(moduleKey, moduleData)); err != nil {
			if record.IsNotFound(err) {
				return nil // No yardius module entry — no open listings to sweep.
			}
			return fmt.Errorf("failed to get yardius module entry of space %s: %w", ownerSpaceID, err)
		}
	}

	listingIDs := make([]string, 0, len(moduleData.OpenListingIDByAssetID))
	for _, listingID := range moduleData.OpenListingIDByAssetID {
		listingIDs = append(listingIDs, listingID)
	}
	slices.Sort(listingIDs)

	for _, listingID := range listingIDs {
		listing := dbo4yardius.NewListingEntry(ownerSpaceID, listingID)
		if err := tx.Get(ctx, listing.Record); err != nil {
			if record.IsNotFound(err) {
				continue
			}
			return fmt.Errorf("failed to read listing %q of space %s: %w", listingID, ownerSpaceID, err)
		}
		requests, err := listAllRequests(ctx, tx, ownerSpaceID, listingID)
		if err != nil {
			return err
		}
		declinedHere := false
		for _, req := range requests {
			if declined[req.ID] || !req.Data.IsPending() || req.Data.RequesterSpaceID != string(requesterSpaceID) {
				continue
			}
			if err = declineRequestEntry(ctx, tx, ownerSpaceID, listingID, req, at, actingUserID); err != nil {
				return err
			}
			declined[req.ID] = true
			declinedHere = true
		}
		if !declinedHere {
			continue
		}
		// A borrow listing awaiting approval returns to `available` once no
		// pending request remains (declineRequestEntry mutated the loaded
		// entries' Status in place, so this reflects the post-decline state).
		if listing.Data.Type == dbo4yardius.ListingTypeBorrow && listing.Data.State == dbo4yardius.StateRequested {
			stillPending := false
			for _, req := range requests {
				if req.Data.IsPending() {
					stillPending = true
					break
				}
			}
			if !stillPending {
				listing.Data.State = dbo4yardius.StateAvailable
				if err = tx.Update(ctx, listing.Key, []update.Update{
					update.ByFieldName("state", dbo4yardius.StateAvailable),
				}); err != nil {
					return fmt.Errorf("failed to return listing %q to available: %w", listingID, err)
				}
			}
		}
	}
	return nil
}
