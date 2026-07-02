package dbo4yardius

import (
	"slices"
	"testing"
	"time"
)

// TestEventTypes_MirrorContract asserts the closed event-type set against
// YARDIUS_EVENT_TYPES in yardius-contract/src/lib/transaction-log.ts — the
// log design must accommodate the full lifecycle even though this module
// currently appends only publish/cancel.
func TestEventTypes_MirrorContract(t *testing.T) {
	want := []EventType{
		"publish", "request", "withdraw", "approve", "decline",
		"handover", "return", "claim", "transfer", "cancel",
	}
	if !slices.Equal(EventTypes, want) {
		t.Errorf("EventTypes = %v, want %v", EventTypes, want)
	}
}

func validLogEntry() *TransactionLogEntryDbo {
	return &TransactionLogEntryDbo{
		Event:               EventPublish,
		At:                  time.Now(),
		ActingMemberSpaceID: "space1",
		ActingMemberID:      "member1",
	}
}

func TestTransactionLogEntryDbo_Validate_Valid(t *testing.T) {
	for _, event := range EventTypes {
		entry := validLogEntry()
		entry.Event = event
		if err := entry.Validate(); err != nil {
			t.Errorf("valid %q entry failed validation: %v", event, err)
		}
	}
}

func TestTransactionLogEntryDbo_Validate_Invalid(t *testing.T) {
	for name, mutate := range map[string]func(*TransactionLogEntryDbo){
		"missing event":               func(v *TransactionLogEntryDbo) { v.Event = "" },
		"unknown event":               func(v *TransactionLogEntryDbo) { v.Event = "renamed" },
		"missing at":                  func(v *TransactionLogEntryDbo) { v.At = time.Time{} },
		"missing actingMemberSpaceID": func(v *TransactionLogEntryDbo) { v.ActingMemberSpaceID = "" },
		"missing actingMemberID":      func(v *TransactionLogEntryDbo) { v.ActingMemberID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			v := validLogEntry()
			mutate(v)
			if err := v.Validate(); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}
