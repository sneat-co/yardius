package dbo4yardius

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/validation"
)

// ListingRequestStatus is the lifecycle status of one request to borrow (on a
// `borrow` Listing) or claim (on a `giveaway` Listing) — one shared shape.
//
// Mirrors ListingRequestStatus / LISTING_REQUEST_STATUSES in
// yardius-contract/src/lib/listing-request.ts.
type ListingRequestStatus string

const (
	RequestStatusPending   ListingRequestStatus = "pending"
	RequestStatusApproved  ListingRequestStatus = "approved"
	RequestStatusDeclined  ListingRequestStatus = "declined"
	RequestStatusWithdrawn ListingRequestStatus = "withdrawn"
)

// ListingRequestStatuses is the closed set of valid listing-request statuses.
// Mirrors LISTING_REQUEST_STATUSES in yardius-contract/src/lib/listing-request.ts.
var ListingRequestStatuses = []ListingRequestStatus{
	RequestStatusPending,
	RequestStatusApproved,
	RequestStatusDeclined,
	RequestStatusWithdrawn,
}

// IsValidListingRequestStatus reports whether v is a member of the closed
// listing-request-status set.
func IsValidListingRequestStatus(v ListingRequestStatus) bool {
	return slices.Contains(ListingRequestStatuses, v)
}

// ValidateListingRequestStatus returns an error if v is not a valid
// listing-request status.
func ValidateListingRequestStatus(v ListingRequestStatus) error {
	if v == "" {
		return validation.NewErrRecordIsMissingRequiredField("status")
	}
	if !IsValidListingRequestStatus(v) {
		return validation.NewErrBadRecordFieldValue("status",
			fmt.Sprintf("unknown listing request status %q, expected one of %v", v, ListingRequestStatuses))
	}
	return nil
}

// RequestsCollection is the Firestore collection name for a listing's
// requests/claims:
// /spaces/{ownerSpaceID}/ext/yardius/listings/{listingID}/requests/{requestID}.
const RequestsCollection = "requests"

// ListingRequestDbo is one request to borrow (on a `borrow` Listing) or claim
// (on a `giveaway` Listing) a Listing, persisted as a subcollection of the
// Listing it targets — /spaces/{ownerSpaceID}/ext/yardius/listings/{listingID}/requests/{requestID}
// — following the same "subcollection beneath the listing" layout as the
// transaction log (dbo4yardius.TransactionLogEntryDbo).
//
// Mirrors IListingRequestDto in yardius-contract/src/lib/listing-request.ts:
// the contract's `id` lives in the record key and the resolved display
// fields (requesterTitle / requesterSpaceTitle) are NOT persisted here — they
// are resolved by the read layer when the contactus member/space mount
// lands. Per REQ borrow-request, requesters are members of a Space other
// than the owning Space (never a member of the owning Space).
type ListingRequestDbo struct {
	// RequesterSpaceID + RequesterMemberID identify the requester: their Space
	// plus their member within that Space. Never the owning Space.
	//
	// RequesterMemberID: the acting user's ID for now (assetus history /
	// TransactionLogEntryDbo.ActingMemberID precedent); resolving it to the
	// contactus member ID of the acting user within the requester's Space
	// lands with the sneat-go mount.
	RequesterSpaceID  string `json:"requesterSpaceID" firestore:"requesterSpaceID"`
	RequesterMemberID string `json:"requesterMemberID" firestore:"requesterMemberID"`

	Status ListingRequestStatus `json:"status" firestore:"status"`

	// CreatedAt is server-assigned when the request is created.
	CreatedAt time.Time `json:"createdAt" firestore:"createdAt"`
}

// IsPending reports whether the request is still awaiting the owning Space's
// decision (the only status from which withdraw/approve/decline are legal).
func (v *ListingRequestDbo) IsPending() bool {
	return v.Status == RequestStatusPending
}

// Validate returns an error if the persisted request is missing a required
// field or carries a value outside the contract's closed sets.
func (v *ListingRequestDbo) Validate() error {
	if strings.TrimSpace(v.RequesterSpaceID) == "" {
		return validation.NewErrRecordIsMissingRequiredField("requesterSpaceID")
	}
	if strings.TrimSpace(v.RequesterMemberID) == "" {
		return validation.NewErrRecordIsMissingRequiredField("requesterMemberID")
	}
	if err := ValidateListingRequestStatus(v.Status); err != nil {
		return err
	}
	if v.CreatedAt.IsZero() {
		return validation.NewErrRecordIsMissingRequiredField("createdAt")
	}
	return nil
}

// ListingRequestEntry is a loaded listing-request record with its key/ID.
type ListingRequestEntry = record.DataWithID[string, *ListingRequestDbo]

// NewListingRequestKey builds the dalgo key for a listing request:
// /spaces/{ownerSpaceID}/ext/yardius/listings/{listingID}/requests/{requestID}.
func NewListingRequestKey(ownerSpaceID coretypes.SpaceID, listingID, requestID string) *dal.Key {
	return dal.NewKeyWithParentAndID(NewListingKey(ownerSpaceID, listingID), RequestsCollection, requestID)
}

// NewListingRequestEntry builds an empty ListingRequestEntry addressed by
// (ownerSpaceID, listingID, requestID).
func NewListingRequestEntry(ownerSpaceID coretypes.SpaceID, listingID, requestID string) (entry ListingRequestEntry) {
	key := NewListingRequestKey(ownerSpaceID, listingID, requestID)
	entry.ID = requestID
	entry.Key = key
	entry.Data = new(ListingRequestDbo)
	entry.Record = dal.NewRecordWithData(key, entry.Data)
	return
}

// ListingRequestsCollectionRef is the dalgo collection ref for a listing's
// requests: /spaces/{ownerSpaceID}/ext/yardius/listings/{listingID}/requests.
func ListingRequestsCollectionRef(ownerSpaceID coretypes.SpaceID, listingID string) dal.CollectionRef {
	return dal.NewCollectionRef(RequestsCollection, "", NewListingKey(ownerSpaceID, listingID))
}
