// Package dbo4yardius defines the persisted yardius records and their dalgo
// keys. Listings live at /spaces/{spaceID}/ext/yardius/listings/{listingID}
// with their append-only transaction log as the "log" sub-collection beneath
// each listing (assetus asset-history precedent) — everything under the
// owning Space's yardius module path per REQ persistence-convention.
package dbo4yardius

import (
	"strings"
	"time"

	"github.com/strongo/validation"
)

// ExtensionID is the yardius space-module ID. Yardius records are persisted
// under /spaces/{spaceID}/ext/yardius/...
const ExtensionID = "yardius"

// ListingsCollection is the Firestore collection name for listings under the
// yardius space module: /spaces/{spaceID}/ext/yardius/listings/{listingID}.
const ListingsCollection = "listings"

// ListingDbo is a published Listing of an Assetus asset owned by a Space.
//
// Mirrors IListingDto in yardius-contract/src/lib/listing.ts. The contract's
// `id` and `spaceID` fields live in the record key
// (/spaces/{spaceID}/ext/yardius/listings/{listingID}), not in the persisted
// data. Per REQ publish-listing the Listing references the Assetus asset BY
// ID ONLY — it MUST NOT duplicate ownership (or any other Assetus) fields,
// which is why this DBO carries no title/condition/owner data.
type ListingDbo struct {
	// AssetID references the Assetus asset — by ID only, never duplicated fields.
	AssetID string `json:"assetID" firestore:"assetID"`

	Type  ListingType  `json:"type" firestore:"type"`
	State ListingState `json:"state" firestore:"state"`

	// Visibility must be permitted by the asset's Assetus visibility per
	// ListingVisibilityCeiling (REQ listing-visibility-ceiling). Always
	// explicit in the persisted record; the members default is applied by the
	// publish facade.
	Visibility ListingVisibility `json:"visibility" firestore:"visibility"`

	// CreatedAt is stamped server-side at publish (facade4yardius.PublishListing).
	CreatedAt time.Time `json:"createdAt" firestore:"createdAt"`

	// CreatedBy is the publishing user (a member of the owning Space).
	CreatedBy string `json:"createdBy" firestore:"createdBy"`
}

// IsOpen reports whether the listing is OPEN (not closed). An asset has at
// most one open Listing at a time (REQ publish-listing).
func (v *ListingDbo) IsOpen() bool {
	return IsOpenState(v.State)
}

// Validate returns an error if the persisted listing is missing a required
// field or carries a value outside the contract's closed sets.
func (v *ListingDbo) Validate() error {
	if strings.TrimSpace(v.AssetID) == "" {
		return validation.NewErrRecordIsMissingRequiredField("assetID")
	}
	if err := ValidateListingType(v.Type); err != nil {
		return err
	}
	if err := ValidateListingState(v.Type, v.State); err != nil {
		return err
	}
	if err := ValidateListingVisibility(v.Visibility); err != nil {
		return err
	}
	if v.CreatedAt.IsZero() {
		return validation.NewErrRecordIsMissingRequiredField("createdAt")
	}
	if strings.TrimSpace(v.CreatedBy) == "" {
		return validation.NewErrRecordIsMissingRequiredField("createdBy")
	}
	return nil
}
