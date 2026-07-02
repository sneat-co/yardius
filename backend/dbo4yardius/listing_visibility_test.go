package dbo4yardius

import (
	"slices"
	"testing"

	"github.com/sneat-co/assetus/backend/const4assetus"
)

// TestListingVisibilityCeiling_MirrorsContract asserts the full ceiling
// mapping, value by value, against the table in REQ listing-visibility-ceiling
// (LISTING_VISIBILITY_CEILING in yardius-contract/src/lib/listing-visibility.ts):
//
//	private            → {private}
//	family             → {private, members}
//	specific_space     → {private}                      (MVP simplification)
//	friends            → {private, members, friends}
//	friends_of_friends → {private, members, friends}
//	public             → {private, members, friends}
func TestListingVisibilityCeiling_MirrorsContract(t *testing.T) {
	want := map[const4assetus.Visibility][]ListingVisibility{
		"private":            {"private"},
		"family":             {"private", "members"},
		"specific_space":     {"private"},
		"friends":            {"private", "members", "friends"},
		"friends_of_friends": {"private", "members", "friends"},
		"public":             {"private", "members", "friends"},
	}
	if len(ListingVisibilityCeiling) != len(want) {
		t.Errorf("ceiling has %d asset visibilities, want %d", len(ListingVisibilityCeiling), len(want))
	}
	for assetVisibility, permitted := range want {
		if got := AllowedListingVisibilities(assetVisibility); !slices.Equal(got, permitted) {
			t.Errorf("AllowedListingVisibilities(%q) = %v, want %v", assetVisibility, got, permitted)
		}
	}
	// Every Assetus visibility value must have a ceiling entry.
	for _, assetVisibility := range const4assetus.Visibilities {
		if _, ok := ListingVisibilityCeiling[assetVisibility]; !ok {
			t.Errorf("ceiling is missing Assetus visibility %q", assetVisibility)
		}
	}
}

func TestIsListingVisibilityAllowed(t *testing.T) {
	if !IsListingVisibilityAllowed(const4assetus.VisibilityFamily, ListingVisibilityMembers) {
		t.Error("family asset must permit a members listing")
	}
	if IsListingVisibilityAllowed(const4assetus.VisibilityFamily, ListingVisibilityFriends) {
		t.Error("family asset must NOT permit a friends listing")
	}
	if IsListingVisibilityAllowed("", ListingVisibilityPrivate) {
		t.Error("unknown asset visibility must permit nothing")
	}
}

func TestDefaultListingVisibility_IsMembers(t *testing.T) {
	// Mirrors DEFAULT_LISTING_VISIBILITY in
	// yardius-contract/src/lib/listing-visibility.ts.
	if DefaultListingVisibility != ListingVisibilityMembers {
		t.Errorf("DefaultListingVisibility = %q, want members", DefaultListingVisibility)
	}
}

func TestValidateListingVisibility(t *testing.T) {
	for _, v := range ListingVisibilities {
		if err := ValidateListingVisibility(v); err != nil {
			t.Errorf("ValidateListingVisibility(%q) = %v, want nil", v, err)
		}
	}
	for _, v := range []ListingVisibility{"", "everyone", "Public"} {
		if err := ValidateListingVisibility(v); err == nil {
			t.Errorf("ValidateListingVisibility(%q) = nil, want an error", v)
		}
	}
}
