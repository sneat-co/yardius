package facade4yardius

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
	"github.com/strongo/random"
)

// logEntryIDLength is the length of a generated transaction-log entry ID.
const logEntryIDLength = 9

// newLogEntryID generates a random transaction-log entry ID.
func newLogEntryID() string {
	return random.ID(logEntryIDLength)
}

// appendTransactionLogEntry appends one entry to a listing's transaction log
// at /spaces/{spaceID}/ext/yardius/listings/{listingID}/log/{entryID} inside
// an existing transaction. It is INSERT-only: existing entries are never
// mutated or removed (REQ transaction-log — the log is append-only).
func appendTransactionLogEntry(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, listingID string, entry *dbo4yardius.TransactionLogEntryDbo) error {
	if err := entry.Validate(); err != nil {
		return fmt.Errorf("invalid transaction log entry: %w", err)
	}
	key := dbo4yardius.NewTransactionLogEntryKey(spaceID, listingID, newLogEntryID())
	if err := tx.Insert(ctx, record.NewRecordWithData(key, entry)); err != nil {
		return fmt.Errorf("failed to insert transaction log entry: %w", err)
	}
	return nil
}
