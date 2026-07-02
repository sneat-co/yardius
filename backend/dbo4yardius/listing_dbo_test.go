package dbo4yardius

import (
	"fmt"
	"testing"
	"time"

	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
)

func validListing() *ListingDbo {
	return &ListingDbo{
		AssetID:    "asset1",
		Type:       ListingTypeBorrow,
		State:      StateAvailable,
		Visibility: ListingVisibilityMembers,
		CreatedAt:  time.Now(),
		CreatedBy:  "user1",
	}
}

func TestListingDbo_Validate_Valid(t *testing.T) {
	if err := validListing().Validate(); err != nil {
		t.Errorf("valid listing failed validation: %v", err)
	}
}

func TestListingDbo_Validate_Invalid(t *testing.T) {
	for name, mutate := range map[string]func(*ListingDbo){
		"missing assetID":        func(v *ListingDbo) { v.AssetID = "" },
		"missing type":           func(v *ListingDbo) { v.Type = "" },
		"unknown type":           func(v *ListingDbo) { v.Type = "sell" },
		"missing state":          func(v *ListingDbo) { v.State = "" },
		"unknown state":          func(v *ListingDbo) { v.State = "paused" },
		"borrow with claimed":    func(v *ListingDbo) { v.State = StateClaimed },
		"giveaway with borrowed": func(v *ListingDbo) { v.Type = ListingTypeGiveaway; v.State = StateBorrowed },
		"missing visibility":     func(v *ListingDbo) { v.Visibility = "" },
		"unknown visibility":     func(v *ListingDbo) { v.Visibility = "everyone" },
		"missing createdAt":      func(v *ListingDbo) { v.CreatedAt = time.Time{} },
		"missing createdBy":      func(v *ListingDbo) { v.CreatedBy = "" },
	} {
		t.Run(name, func(t *testing.T) {
			v := validListing()
			mutate(v)
			if err := v.Validate(); err == nil {
				t.Errorf("expected a validation error for %s", name)
			}
		})
	}
}

func TestListingDbo_IsOpen(t *testing.T) {
	listing := validListing()
	for _, state := range BorrowStates {
		listing.State = state
		if got, want := listing.IsOpen(), state != StateClosed; got != want {
			t.Errorf("IsOpen() in state %q = %v, want %v", state, got, want)
		}
	}
}

// TestNewListingKey_Path verifies listings are persisted under
// /spaces/{spaceID}/ext/yardius/listings/{listingID} (REQ
// persistence-convention: records live under the space-module path).
func TestNewListingKey_Path(t *testing.T) {
	key := NewListingKey("space1", "listing1")
	if got, want := key.String(), "spaces/space1/ext/yardius/listings/listing1"; got != want {
		t.Errorf("listing key path = %q, want %q", got, want)
	}
	if key.Collection() != ListingsCollection {
		t.Errorf("key.Collection() = %v, want %v", key.Collection(), ListingsCollection)
	}
	moduleKey := key.Parent()
	if moduleKey == nil {
		t.Fatal("listing key has no parent (expected the yardius module key)")
	}
	if got := fmt.Sprintf("%v", moduleKey.ID); got != ExtensionID {
		t.Errorf("module key ID = %v, want %v", got, ExtensionID)
	}
	if moduleKey.Collection() != dbo4spaceus.SpaceModulesCollection {
		t.Errorf("module key collection = %v, want %v", moduleKey.Collection(), dbo4spaceus.SpaceModulesCollection)
	}
	spaceKey := moduleKey.Parent()
	if spaceKey == nil {
		t.Fatal("module key has no parent (expected the space key)")
	}
	if got := fmt.Sprintf("%v", spaceKey.ID); got != "space1" {
		t.Errorf("space key ID = %v, want space1", got)
	}
	if spaceKey.Collection() != dbo4spaceus.SpacesCollection {
		t.Errorf("space key collection = %v, want %v", spaceKey.Collection(), dbo4spaceus.SpacesCollection)
	}
}

// TestNewTransactionLogEntryKey_Path verifies the transaction log lives with
// its Listing under the same space-module path:
// /spaces/{spaceID}/ext/yardius/listings/{listingID}/log/{entryID}.
func TestNewTransactionLogEntryKey_Path(t *testing.T) {
	key := NewTransactionLogEntryKey("space1", "listing1", "entry1")
	if got, want := key.String(), "spaces/space1/ext/yardius/listings/listing1/log/entry1"; got != want {
		t.Errorf("log entry key path = %q, want %q", got, want)
	}
}

func TestNewListingEntry(t *testing.T) {
	entry := NewListingEntry("space1", "listing1")
	if entry.ID != "listing1" {
		t.Errorf("entry.ID = %v, want listing1", entry.ID)
	}
	if entry.Data == nil {
		t.Error("entry.Data is nil")
	}
	if entry.Record == nil {
		t.Error("entry.Record is nil")
	}
	if !entry.Key.Equal(NewListingKey("space1", "listing1")) {
		t.Errorf("entry.Key = %v, want the listing key", entry.Key)
	}
}

func TestYardiusSpaceDbo_Validate(t *testing.T) {
	if err := new(YardiusSpaceDbo).Validate(); err != nil {
		t.Errorf("empty module entry failed validation: %v", err)
	}
	valid := &YardiusSpaceDbo{OpenListingIDByAssetID: map[string]string{"asset1": "listing1"}}
	if err := valid.Validate(); err != nil {
		t.Errorf("valid module entry failed validation: %v", err)
	}
	for name, dbo := range map[string]*YardiusSpaceDbo{
		"empty asset ID key":   {OpenListingIDByAssetID: map[string]string{"": "listing1"}},
		"empty listing ID val": {OpenListingIDByAssetID: map[string]string{"asset1": ""}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := dbo.Validate(); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
