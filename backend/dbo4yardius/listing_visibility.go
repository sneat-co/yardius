package dbo4yardius

import (
	"fmt"
	"slices"

	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/strongo/validation"
)

// ListingVisibility is a Listing's own visibility.
//
// Mirrors LISTING_VISIBILITIES in yardius-contract/src/lib/listing-visibility.ts
// (spec display names `Private` / `Members` / `Friends`, persisted as the
// lowercase wire values below):
//   - private — visible only to members of the owning Space;
//   - members — visible to members of the owning Space (reserved distinction
//     from private for future member-subset control; in MVP the two resolve to
//     the same audience, and members is the default);
//   - friends — additionally visible to members of befriended Spaces.
type ListingVisibility string

const (
	ListingVisibilityPrivate ListingVisibility = "private"
	ListingVisibilityMembers ListingVisibility = "members"
	ListingVisibilityFriends ListingVisibility = "friends"
)

// ListingVisibilities is the closed set of valid listing visibilities.
var ListingVisibilities = []ListingVisibility{
	ListingVisibilityPrivate,
	ListingVisibilityMembers,
	ListingVisibilityFriends,
}

// DefaultListingVisibility is the default listing visibility per
// REQ listing-visibility-ceiling. Mirrors DEFAULT_LISTING_VISIBILITY in
// yardius-contract/src/lib/listing-visibility.ts.
const DefaultListingVisibility = ListingVisibilityMembers

// ListingVisibilityCeiling maps an asset's Assetus visibility to the listing
// visibilities permitted for it — the asset visibility is a CEILING on the
// listing's visibility. Publishing with a listing visibility not permitted
// here MUST be rejected with an actionable error telling the user to raise
// the asset's visibility in Assetus first.
//
// Mirrors LISTING_VISIBILITY_CEILING in
// yardius-contract/src/lib/listing-visibility.ts; the keys are the Assetus
// visibility wire values mirrored by
// yardius-contract/src/lib/assetus-visibility.ts (identical to
// const4assetus.Visibility values — Yardius only READS asset visibility).
var ListingVisibilityCeiling = map[const4assetus.Visibility][]ListingVisibility{
	const4assetus.VisibilityPrivate:          {ListingVisibilityPrivate},
	const4assetus.VisibilityFamily:           {ListingVisibilityPrivate, ListingVisibilityMembers},
	const4assetus.VisibilitySpecificSpace:    {ListingVisibilityPrivate}, // MVP simplification.
	const4assetus.VisibilityFriends:          {ListingVisibilityPrivate, ListingVisibilityMembers, ListingVisibilityFriends},
	const4assetus.VisibilityFriendsOfFriends: {ListingVisibilityPrivate, ListingVisibilityMembers, ListingVisibilityFriends},
	const4assetus.VisibilityPublic:           {ListingVisibilityPrivate, ListingVisibilityMembers, ListingVisibilityFriends},
}

// AllowedListingVisibilities returns the listing visibilities permitted for
// an asset with the given Assetus visibility. Pure lookup over
// ListingVisibilityCeiling.
func AllowedListingVisibilities(assetVisibility const4assetus.Visibility) []ListingVisibility {
	return ListingVisibilityCeiling[assetVisibility]
}

// IsListingVisibilityAllowed reports whether a listing with listingVisibility
// may be published for an asset whose Assetus visibility is assetVisibility.
func IsListingVisibilityAllowed(assetVisibility const4assetus.Visibility, listingVisibility ListingVisibility) bool {
	return slices.Contains(ListingVisibilityCeiling[assetVisibility], listingVisibility)
}

// IsValidListingVisibility reports whether v is a member of the closed
// listing-visibility set.
func IsValidListingVisibility(v ListingVisibility) bool {
	return slices.Contains(ListingVisibilities, v)
}

// ValidateListingVisibility returns an error if v is not a valid listing
// visibility.
func ValidateListingVisibility(v ListingVisibility) error {
	if v == "" {
		return validation.NewErrRecordIsMissingRequiredField("visibility")
	}
	if !IsValidListingVisibility(v) {
		return validation.NewErrBadRecordFieldValue("visibility",
			fmt.Sprintf("unknown listing visibility %q, expected one of %v", v, ListingVisibilities))
	}
	return nil
}
