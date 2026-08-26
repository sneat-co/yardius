package facade4yardius

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/assetus/backend/const4assetus"
	"github.com/sneat-co/assetus/backend/dto4assetus"
	"github.com/sneat-co/assetus/backend/facade4assetus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// testUserID is the default acting user (a member of the seeded Space).
const testUserID = "user1"

// nonMemberUserID is a user that is NOT a member of the seeded Space.
const nonMemberUserID = "intruder"

// testSpaceID is the family Space owning the assets/listings in these tests.
const testSpaceID coretypes.SpaceID = "space1"

// newTestDBWithSpace builds an in-memory dalgo DB seeded with a single family
// Space record (members = userIDs), wires facade.GetSneatDB to it, and
// returns the DB. Mirrors the sizeus/assetus facade test harness.
func newTestDBWithSpace(t *testing.T, spaceID coretypes.SpaceID, userIDs ...string) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	seedSpace(t, db, spaceID, userIDs...)
	return facade.WithSneatDB(context.Background(), db), db
}

// seedSpace inserts one family Space with the given members into db.
func seedSpace(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, userIDs ...string) {
	t.Helper()
	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Test family space"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = "seed"
	space.Data.IncreaseVersion(now, "seed")
	space.Data.UserIDs = userIDs
	if err := space.Data.Validate(); err != nil {
		t.Fatalf("seed space invalid: %v", err)
	}
	ctx := context.Background()
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, space.Record)
	}); err != nil {
		t.Fatalf("failed to seed space: %v", err)
	}
}

// userCtx returns a ContextWithUser for the given user.
func userCtx(ctx context.Context, userID string) facade.ContextWithUser {
	return facade.NewContextWithUserID(ctx, userID)
}

// seedAsset creates an Assetus asset in the given Space through the REAL
// assetus facade (Yardius consumes assetus records read-only, so tests seed
// them the same way Assetus writes them) and returns the asset ID.
func seedAsset(t *testing.T, ctx context.Context, spaceID coretypes.SpaceID, status const4assetus.Status, visibility const4assetus.Visibility) string {
	t.Helper()
	created, err := facade4assetus.CreateAsset(userCtx(ctx, testUserID), dto4assetus.CreateAssetRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: spaceID},
		Name:         "Lego box",
		Category:     const4assetus.CategoryToys,
		Condition:    const4assetus.ConditionGood,
		Status:       status,
		Visibility:   visibility,
	})
	if err != nil {
		t.Fatalf("failed to seed asset: %v", err)
	}
	return created.ID
}

// newPublishRequest builds a fully-populated PublishListingRequest.
func newPublishRequest(assetID string) PublishListingRequest {
	return PublishListingRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		AssetID:      assetID,
		Type:         dbo4yardius.ListingTypeBorrow,
		Visibility:   dbo4yardius.ListingVisibilityMembers,
	}
}

// mustPublish publishes a listing as testUserID or fails the test.
func mustPublish(t *testing.T, ctx context.Context, request PublishListingRequest) PublishListingResponse {
	t.Helper()
	response, err := PublishListing(userCtx(ctx, testUserID), request)
	if err != nil {
		t.Fatalf("PublishListing() error: %v", err)
	}
	return response
}

// mustCancel cancels a listing as testUserID or fails the test.
func mustCancel(t *testing.T, ctx context.Context, spaceID coretypes.SpaceID, listingID string) CancelListingResponse {
	t.Helper()
	response, err := CancelListing(userCtx(ctx, testUserID), CancelListingRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: spaceID},
		ListingID:    listingID,
	})
	if err != nil {
		t.Fatalf("CancelListing() error: %v", err)
	}
	return response
}

// readListing loads a listing straight from the DB by its dalgo key.
func readListing(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, listingID string) *dbo4yardius.ListingDbo {
	t.Helper()
	entry := dbo4yardius.NewListingEntry(spaceID, listingID)
	if err := db.Get(context.Background(), entry.Record); err != nil {
		t.Fatalf("failed to read listing %q: %v", listingID, err)
	}
	return entry.Data
}

// listingExists reports whether a listing record exists in the DB.
func listingExists(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, listingID string) bool {
	t.Helper()
	entry := dbo4yardius.NewListingEntry(spaceID, listingID)
	err := db.Get(context.Background(), entry.Record)
	if record.IsNotFound(err) {
		return false
	}
	if err != nil {
		t.Fatalf("failed to check listing %q: %v", listingID, err)
	}
	return true
}

// countListings counts the listing records of a Space.
func countListings(t *testing.T, db dal.DB, spaceID coretypes.SpaceID) int {
	t.Helper()
	q := dal.From(dbo4yardius.ListingsCollectionRef(spaceID)).NewQuery().
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(dbo4yardius.ListingsCollection, reflect.String, new(dbo4yardius.ListingDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(context.Background(), q, db)
	if err != nil {
		t.Fatalf("failed to count listings: %v", err)
	}
	return len(records)
}

// readLog reads a listing's transaction log, ordered by At ascending (stable).
func readLog(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, listingID string) []*dbo4yardius.TransactionLogEntryDbo {
	t.Helper()
	q := dal.From(dbo4yardius.TransactionLogCollectionRef(spaceID, listingID)).NewQuery().
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(dbo4yardius.TransactionLogCollection, reflect.String, new(dbo4yardius.TransactionLogEntryDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(context.Background(), q, db)
	if err != nil {
		t.Fatalf("failed to read transaction log of listing %q: %v", listingID, err)
	}
	entries := make([]*dbo4yardius.TransactionLogEntryDbo, 0, len(records))
	for _, rec := range records {
		entries = append(entries, rec.Data().(*dbo4yardius.TransactionLogEntryDbo))
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].At.Before(entries[j].At) })
	return entries
}

// readModuleEntry loads the yardius space-module entry; returns nil data when
// the entry does not exist yet.
func readModuleEntry(t *testing.T, db dal.DB, spaceID coretypes.SpaceID) *dbo4yardius.YardiusSpaceDbo {
	t.Helper()
	data := new(dbo4yardius.YardiusSpaceDbo)
	key := dbo4spaceus.NewSpaceModuleKey(spaceID, dbo4yardius.ExtensionID)
	err := db.Get(context.Background(), record.NewRecordWithData(key, data))
	if record.IsNotFound(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("failed to read yardius module entry: %v", err)
	}
	return data
}

// seedListing inserts a raw listing record (plus its open-listing index entry
// when the state is open) directly into the DB — used to put a listing into
// mid-lifecycle states that the publish/cancel facade alone cannot reach yet.
func seedListing(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, listingID string, dbo dbo4yardius.ListingDbo) {
	t.Helper()
	if err := dbo.Validate(); err != nil {
		t.Fatalf("seed listing invalid: %v", err)
	}
	ctx := context.Background()
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		entry := dbo4yardius.NewListingEntry(spaceID, listingID)
		*entry.Data = dbo
		if err := tx.Insert(ctx, entry.Record); err != nil {
			return err
		}
		if !dbo.IsOpen() {
			return nil
		}
		moduleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, dbo4yardius.ExtensionID)
		moduleData := &dbo4yardius.YardiusSpaceDbo{
			OpenListingIDByAssetID: map[string]string{dbo.AssetID: listingID},
		}
		moduleData.CreatedAt = time.Now()
		moduleData.CreatedBy = "seed"
		return tx.Set(ctx, record.NewRecordWithData(moduleKey, moduleData))
	}); err != nil {
		t.Fatalf("failed to seed listing: %v", err)
	}
}
