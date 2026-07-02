package dbo4yardius

import (
	"fmt"
	"slices"

	"github.com/strongo/validation"
)

// ListingType is a Listing's transaction type.
//
// Mirrors LISTING_TYPES in yardius-contract/src/lib/listing.ts: exactly
// `borrow` or `giveaway` (wire values are lowercase). Sell / swap / reserve
// are explicitly out of MVP scope.
type ListingType string

const (
	ListingTypeBorrow   ListingType = "borrow"
	ListingTypeGiveaway ListingType = "giveaway"
)

// ListingTypes is the closed set of valid listing types.
var ListingTypes = []ListingType{ListingTypeBorrow, ListingTypeGiveaway}

// IsValidListingType reports whether v is a member of the closed listing-type set.
func IsValidListingType(v ListingType) bool {
	return slices.Contains(ListingTypes, v)
}

// ValidateListingType returns an error if v is not a valid listing type.
func ValidateListingType(v ListingType) error {
	if v == "" {
		return validation.NewErrRecordIsMissingRequiredField("type")
	}
	if !IsValidListingType(v) {
		return validation.NewErrBadRecordFieldValue("type",
			fmt.Sprintf("unknown listing type %q, expected one of %v", v, ListingTypes))
	}
	return nil
}
