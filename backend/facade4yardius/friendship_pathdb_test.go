package facade4yardius

// The dalgo2memory adapter (as of dalgo v0.62.8) stores records by LEAF
// collection name + record ID only, ignoring parent keys — so the linkage
// records of two different spaces (spaces/{x}/ext/linkage and
// spaces/{y}/ext/linkage) collide on ("ext", "linkage") and overwrite each
// other. The friendship tests are inherently two-space tests, so they wrap
// the memory DB in a path-aware decorator that folds the FULL key path into
// the record ID before delegating. Production adapters (Firestore) key by
// full path, so this decorator only reconciles the test double with
// production semantics.

import (
	"context"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo/update"
)

// flattenPathKey folds a parented key into a root-level key whose ID is the
// full key path, e.g. spaces/familyx/ext/linkage → ("ext", "spaces/familyx/ext/linkage").
func flattenPathKey(key *dal.Key) *dal.Key {
	if key == nil || key.Parent() == nil {
		return key
	}
	return dal.NewKeyWithID(key.Collection(), key.String())
}

// flattenPathRecord rebinds a record to its flattened key, sharing the data
// pointer so loads populate the original record's data object.
func flattenPathRecord(record dal.Record) dal.Record {
	if record.Key().Parent() == nil {
		return record
	}
	// Data() is only legal after SetError — mark the record the same way a
	// dalgo adapter would before accessing its data.
	record.SetError(nil)
	return dal.NewRecordWithData(flattenPathKey(record.Key()), record.Data())
}

// pathAwareDB decorates a dal.DB so that record keys keep their full path.
type pathAwareDB struct {
	dal.DB
}

func (db pathAwareDB) Get(ctx context.Context, record dal.Record) error {
	flat := flattenPathRecord(record)
	err := db.DB.Get(ctx, flat)
	if flat != record {
		record.SetError(err)
	}
	return err
}

func (db pathAwareDB) GetMulti(ctx context.Context, records []dal.Record) error {
	flats := make([]dal.Record, len(records))
	for i, record := range records {
		flats[i] = flattenPathRecord(record)
	}
	err := db.DB.GetMulti(ctx, flats)
	if err == nil {
		for i, record := range records {
			if flats[i] == record {
				continue
			}
			if flats[i].Exists() {
				record.SetError(nil)
			} else {
				record.SetError(dal.ErrRecordNotFound)
			}
		}
	}
	return err
}

func (db pathAwareDB) Exists(ctx context.Context, key *dal.Key) (bool, error) {
	return db.DB.Exists(ctx, flattenPathKey(key))
}

func (db pathAwareDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, pathAwareTx{tx})
	}, options...)
}

func (db pathAwareDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, pathAwareReadTx{tx})
	}, options...)
}

// pathAwareReadTx decorates a readonly transaction.
type pathAwareReadTx struct {
	dal.ReadTransaction
}

func (tx pathAwareReadTx) Get(ctx context.Context, record dal.Record) error {
	flat := flattenPathRecord(record)
	err := tx.ReadTransaction.Get(ctx, flat)
	if flat != record {
		record.SetError(err)
	}
	return err
}

func (tx pathAwareReadTx) GetMulti(ctx context.Context, records []dal.Record) error {
	return getMultiFlattened(ctx, tx.ReadTransaction, records)
}

func (tx pathAwareReadTx) Exists(ctx context.Context, key *dal.Key) (bool, error) {
	return tx.ReadTransaction.Exists(ctx, flattenPathKey(key))
}

// pathAwareTx decorates a readwrite transaction.
type pathAwareTx struct {
	dal.ReadwriteTransaction
}

func (tx pathAwareTx) Get(ctx context.Context, record dal.Record) error {
	flat := flattenPathRecord(record)
	err := tx.ReadwriteTransaction.Get(ctx, flat)
	if flat != record {
		record.SetError(err)
	}
	return err
}

func (tx pathAwareTx) GetMulti(ctx context.Context, records []dal.Record) error {
	return getMultiFlattened(ctx, tx.ReadwriteTransaction, records)
}

func (tx pathAwareTx) Exists(ctx context.Context, key *dal.Key) (bool, error) {
	return tx.ReadwriteTransaction.Exists(ctx, flattenPathKey(key))
}

func (tx pathAwareTx) Insert(ctx context.Context, record dal.Record, opts ...dal.InsertOption) error {
	return tx.ReadwriteTransaction.Insert(ctx, flattenPathRecord(record), opts...)
}

func (tx pathAwareTx) InsertMulti(ctx context.Context, records []dal.Record, opts ...dal.InsertOption) error {
	flats := make([]dal.Record, len(records))
	for i, record := range records {
		flats[i] = flattenPathRecord(record)
	}
	return tx.ReadwriteTransaction.InsertMulti(ctx, flats, opts...)
}

func (tx pathAwareTx) Set(ctx context.Context, record dal.Record) error {
	return tx.ReadwriteTransaction.Set(ctx, flattenPathRecord(record))
}

func (tx pathAwareTx) SetMulti(ctx context.Context, records []dal.Record) error {
	flats := make([]dal.Record, len(records))
	for i, record := range records {
		flats[i] = flattenPathRecord(record)
	}
	return tx.ReadwriteTransaction.SetMulti(ctx, flats)
}

// Update emulates field-path updates: dalgo2memory's UpdateRecord only
// applies updates that have a FieldName and SILENTLY DROPS ByFieldPath
// updates (incl. nested DeleteField) that production adapters apply — so the
// decorator applies all updates itself via read-modify-write.
func (tx pathAwareTx) Update(ctx context.Context, key *dal.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	_ = preconditions // not supported by the memory adapter either
	flatKey := flattenPathKey(key)
	data := map[string]any{}
	record := dal.NewRecordWithData(flatKey, &data)
	if err := tx.ReadwriteTransaction.Get(ctx, record); err != nil {
		return err
	}
	for _, upd := range updates {
		applyUpdateToMap(data, upd)
	}
	return tx.ReadwriteTransaction.Set(ctx, dal.NewRecordWithData(flatKey, &data))
}

// applyUpdateToMap applies one update to a decoded record map.
func applyUpdateToMap(data map[string]any, upd update.Update) {
	path := []string(upd.FieldPath())
	if len(path) == 0 {
		name := upd.FieldName()
		if name == "" {
			return
		}
		path = strings.Split(name, ".")
	}
	m := data
	for _, p := range path[:len(path)-1] {
		child, ok := m[p].(map[string]any)
		if !ok {
			if upd.Value() == update.DeleteField {
				return // nothing to delete
			}
			child = map[string]any{}
			m[p] = child
		}
		m = child
	}
	leaf := path[len(path)-1]
	if upd.Value() == update.DeleteField {
		delete(m, leaf)
		return
	}
	m[leaf] = upd.Value()
}

func (tx pathAwareTx) UpdateRecord(ctx context.Context, record dal.Record, updates []update.Update, preconditions ...dal.Precondition) error {
	return tx.ReadwriteTransaction.UpdateRecord(ctx, flattenPathRecord(record), updates, preconditions...)
}

func (tx pathAwareTx) UpdateMulti(ctx context.Context, keys []*dal.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	flats := make([]*dal.Key, len(keys))
	for i, key := range keys {
		flats[i] = flattenPathKey(key)
	}
	return tx.ReadwriteTransaction.UpdateMulti(ctx, flats, updates, preconditions...)
}

func (tx pathAwareTx) Delete(ctx context.Context, key *dal.Key) error {
	return tx.ReadwriteTransaction.Delete(ctx, flattenPathKey(key))
}

func (tx pathAwareTx) DeleteMulti(ctx context.Context, keys []*dal.Key) error {
	flats := make([]*dal.Key, len(keys))
	for i, key := range keys {
		flats[i] = flattenPathKey(key)
	}
	return tx.ReadwriteTransaction.DeleteMulti(ctx, flats)
}

// getMultiFlattened is the shared GetMulti decoration.
func getMultiFlattened(ctx context.Context, session dal.MultiGetter, records []dal.Record) error {
	flats := make([]dal.Record, len(records))
	for i, record := range records {
		flats[i] = flattenPathRecord(record)
	}
	err := session.GetMulti(ctx, flats)
	if err == nil {
		for i, record := range records {
			if flats[i] == record {
				continue
			}
			if flats[i].Exists() {
				record.SetError(nil)
			} else {
				record.SetError(dal.ErrRecordNotFound)
			}
		}
	}
	return err
}
