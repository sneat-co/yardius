package facade4yardius

// Query decoration for the path-aware test double (see friendship_pathdb_test.go).
//
// The base pathAwareDB folds a record's full key path into the record ID for
// Get/Insert/Set/Update so parented records of different spaces don't collide in
// dalgo2memory. But COLLECTION QUERIES were left undecorated: the memory adapter
// returns each record keyed by that folded full-path ID, so query consumers saw
// `record.Key().ID == "spaces/familyx/ext/yardius/listings/loop1/requests/<id>"`
// instead of the bare "<id>" a production adapter returns. Any facade that
// matches a query result by its bare ID (e.g. ApproveRequest selecting the
// request to approve) then failed to find it under this double.
//
// This decorates the transactions' query reader to REBUILD each returned
// record's key from that folded path back into a proper parented key, so
// record.Key().ID is the bare leaf ID (matching production) while a later
// pathAware Update still folds it back to the same stored key. Production
// adapters key by full path, so this only reconciles the double with production.
//
// NOTE: the memory adapter still keys by leaf collection name only, so a query
// on e.g. "requests" returns EVERY listing's requests (parent ignored). Tests
// that need per-listing scoping keep to a single listing-with-requests, matching
// the existing request-facade tests.

import (
	"context"
	"strings"

	"github.com/dal-go/dalgo/dal"
)

func (tx pathAwareReadTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	reader, err := tx.ReadTransaction.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	return unflatteningRecordsReader{reader}, nil
}

func (tx pathAwareTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	reader, err := tx.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	return unflatteningRecordsReader{reader}, nil
}

// unflatteningRecordsReader rewrites each record's folded-path key back to a
// proper parented key on Next().
type unflatteningRecordsReader struct {
	dal.RecordsReader
}

func (r unflatteningRecordsReader) Next() (dal.Record, error) {
	rec, err := r.RecordsReader.Next()
	if err != nil || rec == nil {
		return rec, err
	}
	return unflattenRecord(rec), nil
}

func unflattenRecord(rec dal.Record) dal.Record {
	id, ok := rec.Key().ID.(string)
	if !ok || !strings.Contains(id, "/") {
		return rec // not a folded key
	}
	newKey := unflattenKey(id)
	if newKey == nil {
		return rec
	}
	rec.SetError(nil) // Data() is only legal after SetError.
	newRec := dal.NewRecordWithData(newKey, rec.Data())
	newRec.SetError(nil) // mark the rebuilt record as retrieved for consumers.
	return newRec
}

// unflattenKey rebuilds a parented key from a "col/id/col/id/..." path string.
func unflattenKey(path string) *dal.Key {
	segs := strings.Split(path, "/")
	if len(segs) == 0 || len(segs)%2 != 0 {
		return nil
	}
	var key *dal.Key
	for i := 0; i+1 < len(segs); i += 2 {
		if key == nil {
			key = dal.NewKeyWithID(segs[i], segs[i+1])
		} else {
			key = dal.NewKeyWithParentAndID(key, segs[i], segs[i+1])
		}
	}
	return key
}
