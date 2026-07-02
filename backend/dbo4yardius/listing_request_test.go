package dbo4yardius

import (
	"testing"
	"time"
)

func validListingRequest() *ListingRequestDbo {
	return &ListingRequestDbo{
		RequesterSpaceID:  "space2",
		RequesterMemberID: "user2",
		Status:            RequestStatusPending,
		CreatedAt:         time.Now(),
	}
}

func TestListingRequestDbo_Validate_Valid(t *testing.T) {
	for _, status := range ListingRequestStatuses {
		v := validListingRequest()
		v.Status = status
		if err := v.Validate(); err != nil {
			t.Errorf("valid %q request failed validation: %v", status, err)
		}
	}
}

func TestListingRequestDbo_Validate_Invalid(t *testing.T) {
	for name, mutate := range map[string]func(*ListingRequestDbo){
		"missing requesterSpaceID":  func(v *ListingRequestDbo) { v.RequesterSpaceID = "" },
		"missing requesterMemberID": func(v *ListingRequestDbo) { v.RequesterMemberID = "" },
		"missing status":            func(v *ListingRequestDbo) { v.Status = "" },
		"unknown status":            func(v *ListingRequestDbo) { v.Status = "rejected" },
		"missing createdAt":         func(v *ListingRequestDbo) { v.CreatedAt = time.Time{} },
	} {
		t.Run(name, func(t *testing.T) {
			v := validListingRequest()
			mutate(v)
			if err := v.Validate(); err == nil {
				t.Errorf("expected a validation error for %s", name)
			}
		})
	}
}

func TestListingRequestDbo_IsPending(t *testing.T) {
	for _, status := range ListingRequestStatuses {
		v := validListingRequest()
		v.Status = status
		if got, want := v.IsPending(), status == RequestStatusPending; got != want {
			t.Errorf("IsPending() in status %q = %v, want %v", status, got, want)
		}
	}
}

func TestValidateListingRequestStatus(t *testing.T) {
	for _, status := range ListingRequestStatuses {
		if err := ValidateListingRequestStatus(status); err != nil {
			t.Errorf("ValidateListingRequestStatus(%q) = %v, want nil", status, err)
		}
	}
	for _, status := range []ListingRequestStatus{"", "rejected", "cancelled"} {
		if err := ValidateListingRequestStatus(status); err == nil {
			t.Errorf("ValidateListingRequestStatus(%q) = nil, want an error", status)
		}
	}
}

// TestNewListingRequestKey_Path verifies requests are persisted as a
// subcollection of the Listing they target:
// /spaces/{ownerSpaceID}/ext/yardius/listings/{listingID}/requests/{requestID}.
func TestNewListingRequestKey_Path(t *testing.T) {
	key := NewListingRequestKey("space1", "listing1", "request1")
	if got, want := key.String(), "spaces/space1/ext/yardius/listings/listing1/requests/request1"; got != want {
		t.Errorf("request key path = %q, want %q", got, want)
	}
	if key.Collection() != RequestsCollection {
		t.Errorf("key.Collection() = %v, want %v", key.Collection(), RequestsCollection)
	}
	listingKey := key.Parent()
	if listingKey == nil {
		t.Fatal("request key has no parent (expected the listing key)")
	}
	if !listingKey.Equal(NewListingKey("space1", "listing1")) {
		t.Errorf("request key parent = %v, want the listing key", listingKey)
	}
}

func TestNewListingRequestEntry(t *testing.T) {
	entry := NewListingRequestEntry("space1", "listing1", "request1")
	if entry.ID != "request1" {
		t.Errorf("entry.ID = %v, want request1", entry.ID)
	}
	if entry.Data == nil {
		t.Error("entry.Data is nil")
	}
	if entry.Record == nil {
		t.Error("entry.Record is nil")
	}
	if !entry.Key.Equal(NewListingRequestKey("space1", "listing1", "request1")) {
		t.Errorf("entry.Key = %v, want the listing request key", entry.Key)
	}
}
