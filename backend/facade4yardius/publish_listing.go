package facade4yardius

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/sneat-co/assetus/backend/dal4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/random"
	"github.com/strongo/validation"
)

// listingIDLength is the length of a generated listing ID.
const listingIDLength = 9

// newListingID generates a random listing ID.
func newListingID() string {
	return random.ID(listingIDLength)
}

// PublishListingRequest is the request to publish an Assetus asset of a Space
// as a Listing.
type PublishListingRequest struct {
	dto4spaceus.SpaceRequest

	// AssetID references the Assetus asset owned by the request's Space.
	AssetID string `json:"assetID"`

	Type dbo4yardius.ListingType `json:"type"`

	// Visibility is optional: when empty it defaults to
	// dbo4yardius.DefaultListingVisibility (members).
	Visibility dbo4yardius.ListingVisibility `json:"visibility,omitempty"`
}

// Validate validates the request. Visibility is optional (defaults to members).
func (v PublishListingRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.AssetID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("assetID")
	}
	if err := dbo4yardius.ValidateListingType(v.Type); err != nil {
		return err
	}
	if v.Visibility != "" && !dbo4yardius.IsValidListingVisibility(v.Visibility) {
		return validation.NewErrBadRequestFieldValue("visibility",
			fmt.Sprintf("unknown listing visibility %q", v.Visibility))
	}
	return nil
}

// PublishListingResponse returns the ID and the persisted listing.
type PublishListingResponse struct {
	ID      string                  `json:"id"`
	Listing *dbo4yardius.ListingDbo `json:"listing"`
}

// PublishListing publishes an asset of a Space as a Listing at
// /spaces/{spaceID}/ext/yardius/listings/{listingID}, appending the `publish`
// entry to the listing's transaction log in the same transaction.
//
// Enforced here, per REQ publish-listing / REQ listing-visibility-ceiling /
// REQ assetus-write-boundary:
//   - the caller must be a member of the owning Space (non-members are
//     rejected with facade.ErrUnauthorized by the module space worker before
//     any write — the owning-Space write boundary);
//   - the asset must exist under that Space's assetus module (read-only, via
//     the assetus Go module) — ErrAssetNotFound otherwise;
//   - the asset's ownership status must be `active` — ErrAssetNotActive;
//   - the listing visibility (default members) must be permitted by the
//     asset's Assetus visibility ceiling — ErrListingVisibilityNotAllowed
//     with an error telling the user to raise the asset's visibility in
//     Assetus first;
//   - the asset must have no other OPEN listing — ErrAssetAlreadyListed
//     naming the existing open listing's ID. Publishing again after a listing
//     is closed is allowed.
func PublishListing(ctx facade.ContextWithUser, request PublishListingRequest) (response PublishListingResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	visibility := request.Visibility
	if visibility == "" {
		visibility = dbo4yardius.DefaultListingVisibility
	}
	listingID := newListingID()
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, dbo4yardius.ExtensionID, new(dbo4yardius.YardiusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4yardius.YardiusSpaceDbo]) (err error) {
			if err = params.GetRecords(ctx, tx); err != nil {
				return fmt.Errorf("failed to load space module records: %w", err)
			}

			// An asset has at most one OPEN listing at a time: reject a second
			// open listing naming the existing one.
			if existingID := params.SpaceModuleEntry.Data.OpenListingIDByAssetID[request.AssetID]; existingID != "" {
				return fmt.Errorf(
					"%w: asset %q already has the open listing %q — cancel or close it before publishing the asset again",
					ErrAssetAlreadyListed, request.AssetID, existingID)
			}

			// Read the Assetus asset (read-only — Yardius never writes Assetus
			// records). Loading it under the request's Space also enforces that
			// the asset is owned by that Space.
			asset := dal4assetus.NewAssetEntry(request.SpaceID, request.AssetID)
			if err = tx.Get(ctx, asset.Record); err != nil {
				if record.IsNotFound(err) {
					return fmt.Errorf("%w: asset %q is not owned by space %q",
						ErrAssetNotFound, request.AssetID, request.SpaceID)
				}
				return fmt.Errorf("failed to read asset %q: %w", request.AssetID, err)
			}
			// Defense in depth: besides being addressed under the Space's
			// assetus module path, the asset record itself must declare the
			// publishing Space as its owner.
			if !slices.Contains(asset.Data.SpaceIDs, request.SpaceID) {
				return fmt.Errorf("%w: asset %q is not owned by space %q",
					ErrAssetNotFound, request.AssetID, request.SpaceID)
			}
			if asset.Data.Status != const4assetus.StatusActive {
				return fmt.Errorf("%w: asset %q has ownership status %q, want %q",
					ErrAssetNotActive, request.AssetID, asset.Data.Status, const4assetus.StatusActive)
			}

			// The asset's Assetus visibility is a CEILING on the listing's
			// visibility.
			if !dbo4yardius.IsListingVisibilityAllowed(asset.Data.Visibility, visibility) {
				return fmt.Errorf(
					"%w: asset visibility %q permits listing visibilities %v but %q was requested — raise the asset's visibility in Assetus first",
					ErrListingVisibilityNotAllowed, asset.Data.Visibility,
					dbo4yardius.AllowedListingVisibilities(asset.Data.Visibility), visibility)
			}

			now := params.Started.UTC().Truncate(time.Microsecond)
			entry := dbo4yardius.NewListingEntry(request.SpaceID, listingID)
			*entry.Data = dbo4yardius.ListingDbo{
				AssetID:    request.AssetID,
				Type:       request.Type,
				State:      dbo4yardius.StateAvailable,
				Visibility: visibility,
				CreatedAt:  now, // server-assigned publish timestamp
				CreatedBy:  params.UserID(),
			}
			if err = entry.Data.Validate(); err != nil {
				return fmt.Errorf("formed listing is not valid: %w", err)
			}
			if err = tx.Insert(ctx, entry.Record); err != nil {
				return fmt.Errorf("failed to insert listing record: %w", err)
			}

			// Append the publish event to the listing's append-only transaction
			// log in the same transaction.
			//
			// ActingMemberID: the acting user's ID for now (assetus history
			// ActorRef precedent); resolving it to the contactus member ID of
			// the acting user within the owning Space lands with the sneat-go
			// mount.
			logEntry := &dbo4yardius.TransactionLogEntryDbo{
				Event:               dbo4yardius.EventPublish,
				At:                  now,
				ActingMemberSpaceID: string(request.SpaceID),
				ActingMemberID:      params.UserID(),
			}
			if err = appendTransactionLogEntry(ctx, tx, request.SpaceID, listingID, logEntry); err != nil {
				return err
			}

			// Record the new open listing in the module entry's
			// single-open-listing index.
			if params.SpaceModuleEntry.Data.OpenListingIDByAssetID == nil {
				params.SpaceModuleEntry.Data.OpenListingIDByAssetID = make(map[string]string, 1)
			}
			params.SpaceModuleEntry.Data.OpenListingIDByAssetID[request.AssetID] = listingID
			if params.SpaceModuleEntry.Record.Exists() {
				params.AddSpaceModuleUpdates(update.ByFieldPath([]string{"openListingIDByAssetID", request.AssetID}, listingID))
			} else {
				params.SpaceModuleEntry.Data.CreatedAt = now
				params.SpaceModuleEntry.Data.CreatedBy = params.UserID()
				if err = tx.Insert(ctx, params.SpaceModuleEntry.Record); err != nil {
					return fmt.Errorf("failed to insert yardius module entry: %w", err)
				}
			}

			response.ID = listingID
			response.Listing = entry.Data
			return nil
		})
	if err != nil {
		return PublishListingResponse{}, err
	}
	return
}
