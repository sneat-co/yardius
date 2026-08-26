package dbo4yardius

import (
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ListingEntry is a loaded listing record with its key/ID.
type ListingEntry = record.DataWithID[string, *ListingDbo]

// NewListingKey builds the dalgo key for a listing:
// /spaces/{spaceID}/ext/yardius/listings/{listingID}.
func NewListingKey(spaceID coretypes.SpaceID, listingID string) *record.Key {
	spaceModuleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, ExtensionID)
	return record.NewKeyWithParentAndID(spaceModuleKey, ListingsCollection, listingID)
}

// NewListingEntry builds an empty ListingEntry addressed by
// (spaceID, listingID).
func NewListingEntry(spaceID coretypes.SpaceID, listingID string) (entry ListingEntry) {
	key := NewListingKey(spaceID, listingID)
	entry.ID = listingID
	entry.Key = key
	entry.Data = new(ListingDbo)
	entry.Record = record.NewRecordWithData(key, entry.Data)
	return
}

// ListingsCollectionRef is the dalgo collection ref for a space's listings:
// /spaces/{spaceID}/ext/yardius/listings.
func ListingsCollectionRef(spaceID coretypes.SpaceID) dal.CollectionRef {
	spaceModuleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, ExtensionID)
	return dal.NewCollectionRef(ListingsCollection, "", spaceModuleKey)
}

// NewTransactionLogEntryKey builds the dalgo key for a listing's transaction
// log entry: /spaces/{spaceID}/ext/yardius/listings/{listingID}/log/{entryID}.
func NewTransactionLogEntryKey(spaceID coretypes.SpaceID, listingID, entryID string) *record.Key {
	return record.NewKeyWithParentAndID(NewListingKey(spaceID, listingID), TransactionLogCollection, entryID)
}

// TransactionLogCollectionRef is the dalgo collection ref for a listing's
// transaction log: /spaces/{spaceID}/ext/yardius/listings/{listingID}/log.
func TransactionLogCollectionRef(spaceID coretypes.SpaceID, listingID string) dal.CollectionRef {
	return dal.NewCollectionRef(TransactionLogCollection, "", NewListingKey(spaceID, listingID))
}
