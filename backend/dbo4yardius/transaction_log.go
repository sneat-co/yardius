package dbo4yardius

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/strongo/validation"
)

// EventType is a lifecycle event type recorded in a Listing's per-listing
// transaction log, per REQ transaction-log.
//
// Mirrors YARDIUS_EVENT_TYPES in yardius-contract/src/lib/transaction-log.ts.
// This task's facade appends only publish/cancel; the remaining types are
// declared so the log design accommodates the full lifecycle without
// reshaping (request, withdraw, approve, decline, handover, return, claim,
// transfer arrive with later tasks).
type EventType string

const (
	EventPublish  EventType = "publish"
	EventRequest  EventType = "request"
	EventWithdraw EventType = "withdraw"
	EventApprove  EventType = "approve"
	EventDecline  EventType = "decline"
	EventHandover EventType = "handover"
	EventReturn   EventType = "return"
	EventClaim    EventType = "claim"
	EventTransfer EventType = "transfer"
	EventCancel   EventType = "cancel"
)

// EventTypes is the closed set of transaction-log event types.
var EventTypes = []EventType{
	EventPublish,
	EventRequest,
	EventWithdraw,
	EventApprove,
	EventDecline,
	EventHandover,
	EventReturn,
	EventClaim,
	EventTransfer,
	EventCancel,
}

// IsValidEventType reports whether v is a member of the closed event-type set.
func IsValidEventType(v EventType) bool {
	return slices.Contains(EventTypes, v)
}

// TransactionLogCollection is the Firestore collection name for a listing's
// transaction log:
// /spaces/{spaceID}/ext/yardius/listings/{listingID}/log/{entryID}.
const TransactionLogCollection = "log"

// TransactionLogEntryDbo is one entry in a Listing's transaction log, per
// REQ transaction-log: every lifecycle event is appended with its event type,
// timestamp, and acting member.
//
// Mirrors ITransactionLogEntry in yardius-contract/src/lib/transaction-log.ts
// (the contract's ISO-string `at` is persisted as a Firestore timestamp). The
// log is APPEND-ONLY: entries are written with insert-only operations
// (facade4yardius appends via tx.Insert) and are never mutated or deleted by
// any normal operation.
type TransactionLogEntryDbo struct {
	Event EventType `json:"event" firestore:"event"`

	// At is server-assigned when the event is appended.
	At time.Time `json:"at" firestore:"at"`

	// ActingMemberSpaceID + ActingMemberID identify the acting member: their
	// Space plus their member ID within that Space. For owner-side events
	// (publish, approve, decline, handover, return, cancel) this is a member
	// of the owning Space; for requester-side events (request, withdraw,
	// claim) it is a member of the requesting/claiming Space.
	ActingMemberSpaceID string `json:"actingMemberSpaceID" firestore:"actingMemberSpaceID"`
	ActingMemberID      string `json:"actingMemberID" firestore:"actingMemberID"`
}

// Validate returns an error if the log entry is missing a required field or
// carries an unknown event type.
func (v *TransactionLogEntryDbo) Validate() error {
	if v.Event == "" {
		return validation.NewErrRecordIsMissingRequiredField("event")
	}
	if !IsValidEventType(v.Event) {
		return validation.NewErrBadRecordFieldValue("event",
			fmt.Sprintf("unknown event type %q, expected one of %v", v.Event, EventTypes))
	}
	if v.At.IsZero() {
		return validation.NewErrRecordIsMissingRequiredField("at")
	}
	if strings.TrimSpace(v.ActingMemberSpaceID) == "" {
		return validation.NewErrRecordIsMissingRequiredField("actingMemberSpaceID")
	}
	if strings.TrimSpace(v.ActingMemberID) == "" {
		return validation.NewErrRecordIsMissingRequiredField("actingMemberID")
	}
	return nil
}
