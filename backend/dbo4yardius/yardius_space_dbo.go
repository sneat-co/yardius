package dbo4yardius

import (
	"fmt"

	"github.com/strongo/strongoapp/with"
	"github.com/strongo/validation"
)

// YardiusSpaceDbo is the yardius module entry for a Space, persisted at
// /spaces/{spaceID}/ext/yardius. Besides being required by the
// membership-gated module space worker (dal4spaceus), it carries the
// open-listing index that enforces the single-open-listing rule
// transactionally.
type YardiusSpaceDbo struct {
	with.CreatedFields

	// OpenListingIDByAssetID indexes the single OPEN listing per asset
	// (REQ publish-listing: an asset has at most one open Listing at a time).
	// The publish facade rejects a second open listing by naming the listing
	// ID found here; cancel (and, in later tasks, any lifecycle close)
	// removes the asset's entry in the same transaction that closes the
	// listing.
	OpenListingIDByAssetID map[string]string `json:"openListingIDByAssetID,omitempty" firestore:"openListingIDByAssetID,omitempty"`
}

// Validate returns an error if the module entry is not valid.
func (v *YardiusSpaceDbo) Validate() error {
	for assetID, listingID := range v.OpenListingIDByAssetID {
		if assetID == "" {
			return validation.NewErrBadRecordFieldValue("openListingIDByAssetID", "has an empty asset ID key")
		}
		if listingID == "" {
			return validation.NewErrBadRecordFieldValue(
				fmt.Sprintf("openListingIDByAssetID.%s", assetID), "listing ID is empty")
		}
	}
	return nil
}
