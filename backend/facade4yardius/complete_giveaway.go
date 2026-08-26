package facade4yardius

import (
	"fmt"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/assetus/backend/dto4assetus"
	"github.com/sneat-co/assetus/backend/facade4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/validation"
)

// transferAssetFunc is the shape of the Assetus ownership-transfer
// invocation CompleteGiveaway calls. Extracted as a package-level var (not a
// direct call to facade4assetus.TransferAsset) so tests can inject a failure
// without touching Assetus records — see transfer_asset_test.go's
// TestCompleteGiveaway_TransferFailureLeavesListingClaimed, which is how the
// yardius/yardius-mvp#ac:giveaway-transfer-failure-stays-claimed AC is
// asserted without depending on a real failure condition inside Assetus.
type transferAssetFunc func(ctx facade.ContextWithUser, request dto4assetus.TransferAssetRequest) (dto4assetus.TransferAssetResponse, error)

// transferAsset is the real Assetus ownership-transfer invocation by
// default. Tests reassign this var to a fake and MUST restore it
// (t.Cleanup) since it is shared package state.
var transferAsset transferAssetFunc = facade4assetus.TransferAsset

// CompleteGiveawayRequest is the request to complete a `giveaway` Listing
// that has a selected claimant. Owner-side operation: SpaceRequest.SpaceID is
// the Listing's OWNING Space (mirroring ConfirmHandover / ConfirmReturn).
type CompleteGiveawayRequest struct {
	dto4spaceus.SpaceRequest
	ListingID string `json:"listingID"`
}

// Validate validates the request.
func (v CompleteGiveawayRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.ListingID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("listingID")
	}
	return nil
}

// CompleteGiveawayResponse returns the closed listing and the asset's new
// Assetus owner as confirmed by the transfer invocation.
type CompleteGiveawayResponse struct {
	ID      string                  `json:"id"`
	Listing *dbo4yardius.ListingDbo `json:"listing"`
	Owner   dto4assetus.OwnerRefDTO `json:"owner"`
}

// CompleteGiveaway completes a `giveaway` Listing's final leg
// (`claimed → transferred → closed`, per REQ giveaway-transfers-ownership):
// it invokes the Assetus ownership-transfer operation
// (facade4assetus.TransferAsset, via the transferAsset var) to move the asset
// from the owning Space to the selected claimant's Space, then appends the
// `transfer` entry to the listing's transaction log and closes the listing —
// all only after the transfer has already succeeded.
//
// # Two-phase design — why the transfer is NOT nested inside a Yardius transaction
//
// facade4assetus.TransferAsset runs its own dalgo transaction
// (dal4assetus.RunAssetWorker) against a different module's records; it
// cannot be composed into the Yardius module-space-worker transaction
// (dal4spaceus.RunModuleSpaceWorkerWithUserCtx). CompleteGiveaway therefore
// runs in three phases:
//
//  1. A READ-ONLY Yardius transaction validates the listing (exists, is a
//     `giveaway` listing, is `claimed`) and resolves the destination Space —
//     the selected claimant's Space, read from the `approved` claim record
//     (never supplied by the caller, so it can't be spoofed). No write
//     happens in this phase.
//  2. The Assetus transfer is invoked OUTSIDE any Yardius transaction. Per
//     REQ giveaway-transfer-failure-stays-claimed: if this fails, CompleteGiveaway
//     returns immediately, wrapped in ErrAssetTransferFailed — NOTHING in
//     Yardius has been written yet at this point (phase 1 was read-only), so
//     the listing is left exactly as it was (`claimed`) with no partial write
//     to roll back.
//  3. Only once the transfer has succeeded does a second Yardius transaction
//     append the `transfer` log entry and close the listing. Mirrors
//     ConfirmReturn's single-entry auto-close leg: `transferred` is an
//     auto-close state (dbo4yardius.autoCloseStates), so the whole
//     `claimed → transferred → closed` leg is recorded as exactly one
//     `transfer` log entry and the state is written directly to `closed`.
//
// This also satisfies REQ assetus-write-boundary /
// yardius/yardius-mvp#ac:yardius-never-writes-assetus: the transferAsset
// invocation in phase 2 is the ONLY point in this function — and, per the
// package doc, in the whole facade4yardius package — that mutates an Assetus
// record; everything phase 1 and phase 3 touch is a Yardius record.
//
// Owner-only: membership of the owning Space is enforced by the module space
// worker in phases 1 and 3 (non-members — including the claimant — are
// rejected with facade.ErrUnauthorized before any write).
func CompleteGiveaway(ctx facade.ContextWithUser, request CompleteGiveawayRequest) (response CompleteGiveawayResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}

	// Phase 1: read-only validation + resolve the destination Space.
	var assetID string
	var destSpaceID coretypes.SpaceID
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			listing := dbo4yardius.NewListingEntry(request.SpaceID, request.ListingID)
			if err = tx.Get(ctx, listing.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: listing %q does not exist in space %q",
						ErrListingNotFound, request.ListingID, request.SpaceID)
				}
				return fmt.Errorf("failed to read listing %q: %w", request.ListingID, err)
			}
			if listing.Data.Type != dbo4yardius.ListingTypeGiveaway {
				return fmt.Errorf("%w: listing %q is a %q listing",
					ErrListingNotGiveawayType, request.ListingID, listing.Data.Type)
			}
			if listing.Data.State != dbo4yardius.StateClaimed {
				return fmt.Errorf("%w: listing %q is %q",
					ErrListingNotClaimed, request.ListingID, listing.Data.State)
			}

			claims, err := listAllRequests(ctx, tx, request.SpaceID, request.ListingID)
			if err != nil {
				return err
			}
			var approved *dbo4yardius.ListingRequestEntry
			for i := range claims {
				if claims[i].Data.Status == dbo4yardius.RequestStatusApproved {
					approved = &claims[i]
					break
				}
			}
			if approved == nil {
				// Should not happen: SelectClaimant is the only path to
				// `claimed` and it always approves exactly one claim first.
				return fmt.Errorf("%w: listing %q has no approved claim", ErrRequestNotFound, request.ListingID)
			}

			assetID = listing.Data.AssetID
			destSpaceID = coretypes.SpaceID(approved.Data.RequesterSpaceID)
			return nil
		})
	if err != nil {
		return CompleteGiveawayResponse{}, err
	}

	// Phase 2: invoke the Assetus ownership-transfer operation — see the
	// func doc for why this happens outside any Yardius transaction and why
	// a failure here is safe (no Yardius write has happened yet).
	transferResp, err := transferAsset(ctx, dto4assetus.TransferAssetRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: request.SpaceID},
		AssetID:      assetID,
		ToSpaceID:    destSpaceID,
	})
	if err != nil {
		return CompleteGiveawayResponse{}, fmt.Errorf("%w: %w", ErrAssetTransferFailed, err)
	}

	// Phase 3: the transfer succeeded — close out the Yardius side.
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			if err = params.GetRecords(ctx, tx); err != nil {
				return fmt.Errorf("failed to load space module records: %w", err)
			}

			listing := dbo4yardius.NewListingEntry(request.SpaceID, request.ListingID)
			if err = tx.Get(ctx, listing.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: listing %q does not exist in space %q",
						ErrListingNotFound, request.ListingID, request.SpaceID)
				}
				return fmt.Errorf("failed to read listing %q: %w", request.ListingID, err)
			}
			if listing.Data.State != dbo4yardius.StateClaimed {
				// The asset has ALREADY been transferred in phase 2 at this
				// point; a concurrent modification here cannot be retried by
				// re-running the transfer. Out of scope for the single-writer
				// MVP (no concurrent-mutation path reaches this state
				// between phases 1 and 3 today) but guarded defensively.
				return fmt.Errorf("%w: listing %q is %q", ErrListingNotClaimed, request.ListingID, listing.Data.State)
			}

			// Append the transfer event to the listing's append-only
			// transaction log BEFORE closing — see the func doc for why this
			// single entry covers the whole claimed → transferred → closed
			// leg (mirrors ConfirmReturn's `return` entry).
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventTransfer,
				At:                  params.Started,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.SpaceID, request.ListingID, logEntry); err != nil {
				return err
			}

			// claimed → closed (via the unobserved `transferred` auto-close
			// hop — see func doc).
			listing.Data.State = dbo4yardius.StateClosed
			if err = tx.Update(ctx, listing.Key, []update.Update{
				update.ByFieldName("state", dbo4yardius.StateClosed),
			}); err != nil {
				return fmt.Errorf("failed to close listing %q after transfer: %w", request.ListingID, err)
			}

			// Clear the asset's single-open-listing index entry so
			// publishing the asset again after close is allowed (mirrors
			// CancelListing / ConfirmReturn).
			openListings := params.SpaceModuleEntry.Data.OpenListingIDByAssetID
			if openListings[listing.Data.AssetID] == request.ListingID {
				delete(openListings, listing.Data.AssetID)
				if params.SpaceModuleEntry.Record.Exists() {
					params.AddSpaceModuleUpdates(update.ByFieldName("openListingIDByAssetID", openListings))
				}
			}

			response.ID = request.ListingID
			response.Listing = listing.Data
			response.Owner = transferResp.Owner
			return nil
		})
	if err != nil {
		return CompleteGiveawayResponse{}, err
	}
	return
}
