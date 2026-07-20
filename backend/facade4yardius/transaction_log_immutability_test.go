package facade4yardius

import (
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/yardius/backend/dbo4yardius"
)

// assertLogPrefixUnchanged asserts that curr starts with exactly the same
// entries as prev, byte-identical, in the same order (REQ transaction-log:
// the log is append-only — no normal Yardius operation may mutate or delete
// a previously written entry, it may only append new ones).
func assertLogPrefixUnchanged(t *testing.T, prev, curr []*dbo4yardius.TransactionLogEntryDbo) {
	t.Helper()
	if len(curr) < len(prev) {
		t.Fatalf("transaction log shrank from %d to %d entries — an entry was deleted", len(prev), len(curr))
	}
	for i := range prev {
		if *curr[i] != *prev[i] {
			t.Errorf("transaction log entry %d was mutated: before=%+v, after=%+v (the log must be append-only)",
				i, *prev[i], *curr[i])
		}
	}
}

// assertLogEntry asserts one log entry's event type and acting member, and
// that its timestamp was stamped (non-zero).
func assertLogEntry(t *testing.T, entry *dbo4yardius.TransactionLogEntryDbo, wantEvent dbo4yardius.EventType, wantSpaceID coretypes.SpaceID, wantMemberID string) {
	t.Helper()
	if entry.Event != wantEvent {
		t.Errorf("log entry event = %q, want %q", entry.Event, wantEvent)
	}
	if entry.At.IsZero() {
		t.Errorf("log entry %q timestamp is zero", entry.Event)
	}
	if entry.ActingMemberSpaceID != string(wantSpaceID) || entry.ActingMemberID != wantMemberID {
		t.Errorf("log entry %q acting member = %s/%s, want %s/%s",
			entry.Event, entry.ActingMemberSpaceID, entry.ActingMemberID, wantSpaceID, wantMemberID)
	}
}

// assertLogEventSet asserts that a contiguous slice of the log holds exactly
// one entry per wantEvents (as a set, order-independent) and that every
// entry in it carries a stamped timestamp and the given acting member.
//
// Multiple entries appended within the SAME facade transaction share the
// exact same server-assigned timestamp (params.Started) — e.g. the `approve`
// entry and the auto-declined-request `decline` entries ApproveRequest
// appends, or the `decline` and `cancel` entries CancelListing appends — so
// their relative order within the log is not part of the append-only
// contract this test verifies (readLog only guarantees a stable sort by
// timestamp) and must not be asserted positionally.
func assertLogEventSet(t *testing.T, entries []*dbo4yardius.TransactionLogEntryDbo, wantEvents []dbo4yardius.EventType, wantSpaceID coretypes.SpaceID, wantMemberID string) {
	t.Helper()
	if len(entries) != len(wantEvents) {
		t.Fatalf("log slice has %d entries, want %d matching %v", len(entries), len(wantEvents), wantEvents)
	}
	got := make([]dbo4yardius.EventType, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Event)
		if entry.At.IsZero() {
			t.Errorf("log entry %q timestamp is zero", entry.Event)
		}
		if entry.ActingMemberSpaceID != string(wantSpaceID) || entry.ActingMemberID != wantMemberID {
			t.Errorf("log entry %q acting member = %s/%s, want %s/%s",
				entry.Event, entry.ActingMemberSpaceID, entry.ActingMemberID, wantSpaceID, wantMemberID)
		}
	}
	want := slices.Clone(wantEvents)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("log slice events = %v, want %v (order-independent — see func doc)", got, want)
	}
}

// step drives one facade call (via fn), re-reads the listing's transaction
// log, asserts the log only grew by appending (assertLogPrefixUnchanged
// against the previous snapshot), and returns the new snapshot for the next
// step's comparison.
func step(t *testing.T, db dal.DB, listingID string, prev []*dbo4yardius.TransactionLogEntryDbo, fn func()) []*dbo4yardius.TransactionLogEntryDbo {
	t.Helper()
	fn()
	curr := readLog(t, db, testSpaceID, listingID)
	assertLogPrefixUnchanged(t, prev, curr)
	return curr
}

// Verifies: yardius/yardius-mvp#ac:transaction-log-append-only. Drives the
// full borrow-completion happy path — publish, two requests, approve (which
// auto-declines the other request), handover, return — through the REAL
// facades, snapshotting the transaction log after every single operation.
// At every step the log may only grow by appending: every previously written
// entry must stay byte-identical (no mutation, no deletion), and the final
// log has exactly one entry per event with the correct event type, a
// stamped timestamp, and the correct acting member.
func TestTransactionLog_ImmutableAcrossFullBorrowLifecycle(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	log := readLog(t, db, testSpaceID, listingID)
	if len(log) != 1 {
		t.Fatalf("log after publish has %d entries, want 1", len(log))
	}
	assertLogEntry(t, log[0], dbo4yardius.EventPublish, testSpaceID, testUserID)

	var first, second RequestToBorrowResponse
	log = step(t, db, listingID, log, func() {
		first = mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	})
	log = step(t, db, listingID, log, func() {
		second = mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)
	})
	log = step(t, db, listingID, log, func() {
		if _, err := ApproveRequest(userCtx(ctx, testUserID), newApproveRequest(listingID, first.ID)); err != nil {
			t.Fatalf("ApproveRequest() error: %v", err)
		}
	})
	log = step(t, db, listingID, log, func() {
		mustConfirmHandover(t, ctx, listingID)
	})
	log = step(t, db, listingID, log, func() {
		mustConfirmReturn(t, ctx, listingID)
	})

	if got := eventsOf(log); len(got) != 7 {
		t.Fatalf("final log events = %v, want 7 entries (publish request request approve decline handover return)", got)
	}
	assertLogEntry(t, log[0], dbo4yardius.EventPublish, testSpaceID, testUserID)
	assertLogEntry(t, log[1], dbo4yardius.EventRequest, requesterSpaceY, requesterUserY)
	assertLogEntry(t, log[2], dbo4yardius.EventRequest, requesterSpaceZ, requesterUserZ)
	// approve + the auto-declined-request decline are appended in the same
	// ApproveRequest transaction (same timestamp) — order between them is not
	// part of the append-only contract, see assertLogEventSet's doc.
	assertLogEventSet(t, log[3:5], []dbo4yardius.EventType{dbo4yardius.EventApprove, dbo4yardius.EventDecline}, testSpaceID, testUserID)
	assertLogEntry(t, log[5], dbo4yardius.EventHandover, testSpaceID, testUserID)
	assertLogEntry(t, log[6], dbo4yardius.EventReturn, testSpaceID, testUserID)

	// second's request was auto-declined by the approve sweep, not approved.
	if got := readRequest(t, db, listingID, second.ID).Status; got != dbo4yardius.RequestStatusDeclined {
		t.Errorf("second request status = %q, want declined", got)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateClosed {
		t.Errorf("listing state = %q, want closed", got)
	}
}

// Verifies: yardius/yardius-mvp#ac:transaction-log-append-only,
// yardius/yardius-mvp#ac:owner-cancels-listing. Sweeps the remaining
// borrow-completion-domain facades not exercised by the happy-path sweep —
// withdraw and owner-cancel (which itself declines every pending request) —
// asserting the same append-only guarantee at every step.
func TestTransactionLog_ImmutableAcrossWithdrawAndCancel(t *testing.T) {
	ctx, db, listingID := setupBorrowListing(t)
	log := readLog(t, db, testSpaceID, listingID)

	var first, second RequestToBorrowResponse
	log = step(t, db, listingID, log, func() {
		first = mustRequestToBorrow(t, ctx, requesterUserY, requesterSpaceY, listingID)
	})
	log = step(t, db, listingID, log, func() {
		second = mustRequestToBorrow(t, ctx, requesterUserZ, requesterSpaceZ, listingID)
	})
	log = step(t, db, listingID, log, func() {
		if _, err := WithdrawRequest(userCtx(ctx, requesterUserY), newWithdrawRequest(requesterSpaceY, listingID, first.ID)); err != nil {
			t.Fatalf("WithdrawRequest() error: %v", err)
		}
	})
	log = step(t, db, listingID, log, func() {
		mustCancel(t, ctx, testSpaceID, listingID)
	})

	// Cancel declines every PENDING request: first is already withdrawn (not
	// pending) so cancel only declines second — one decline entry, then cancel.
	if got := eventsOf(log); len(got) != 6 {
		t.Fatalf("final log events = %v, want 6 entries (publish request request withdraw decline cancel)", got)
	}
	assertLogEntry(t, log[0], dbo4yardius.EventPublish, testSpaceID, testUserID)
	assertLogEntry(t, log[1], dbo4yardius.EventRequest, requesterSpaceY, requesterUserY)
	assertLogEntry(t, log[2], dbo4yardius.EventRequest, requesterSpaceZ, requesterUserZ)
	assertLogEntry(t, log[3], dbo4yardius.EventWithdraw, requesterSpaceY, requesterUserY)
	// decline (of second, the only still-pending request) + cancel are
	// appended in the same CancelListing transaction (same timestamp) — order
	// between them is not part of the append-only contract, see
	// assertLogEventSet's doc.
	assertLogEventSet(t, log[4:6], []dbo4yardius.EventType{dbo4yardius.EventDecline, dbo4yardius.EventCancel}, testSpaceID, testUserID)

	if got := readRequest(t, db, listingID, first.ID).Status; got != dbo4yardius.RequestStatusWithdrawn {
		t.Errorf("first (withdrawn) request status = %q, want withdrawn", got)
	}
	if got := readRequest(t, db, listingID, second.ID).Status; got != dbo4yardius.RequestStatusDeclined {
		t.Errorf("second request status = %q, want declined by the cancel sweep", got)
	}
	if got := readListing(t, db, testSpaceID, listingID).State; got != dbo4yardius.StateClosed {
		t.Errorf("listing state = %q, want closed", got)
	}
}
