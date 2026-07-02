package dbo4yardius

import (
	"fmt"
	"slices"

	"github.com/strongo/validation"
)

// ListingState is any listing lifecycle state — the union of the two
// lifecycles' states. Which set applies is discriminated by the Listing's
// `type` (see ListingDbo).
//
// Mirrors BORROW_STATES in yardius-contract/src/lib/borrow-state.ts and
// GIVEAWAY_STATES in yardius-contract/src/lib/giveaway-state.ts (spec display
// names are TitleCase; persisted wire values are the lowercase values below).
type ListingState string

const (
	StateAvailable   ListingState = "available"
	StateRequested   ListingState = "requested"
	StateApproved    ListingState = "approved"
	StateBorrowed    ListingState = "borrowed"
	StateReturned    ListingState = "returned"
	StateClaimed     ListingState = "claimed"
	StateTransferred ListingState = "transferred"
	StateClosed      ListingState = "closed"
)

// BorrowStates is the closed set of borrow-listing lifecycle states.
// Mirrors BORROW_STATES in yardius-contract/src/lib/borrow-state.ts.
var BorrowStates = []ListingState{
	StateAvailable,
	StateRequested,
	StateApproved,
	StateBorrowed,
	StateReturned,
	StateClosed,
}

// GiveawayStates is the closed set of give-away-listing lifecycle states.
// Mirrors GIVEAWAY_STATES in yardius-contract/src/lib/giveaway-state.ts.
var GiveawayStates = []ListingState{
	StateAvailable,
	StateClaimed,
	StateTransferred,
	StateClosed,
}

// StateTransitionTable is a lifecycle's legal transitions as data: for each
// state, the exact set of states it may move to. Any transition not present
// in the table MUST be rejected.
//
// Mirrors StateTransitionTable in yardius-contract/src/lib/state-transitions.ts.
type StateTransitionTable map[ListingState][]ListingState

// BorrowStateTransitions is the legal borrow-lifecycle transition table.
// Mirrors BORROW_STATE_TRANSITIONS in yardius-contract/src/lib/borrow-state.ts.
var BorrowStateTransitions = StateTransitionTable{
	StateAvailable: {StateRequested, StateClosed},
	StateRequested: {StateApproved, StateAvailable, StateClosed},
	StateApproved:  {StateBorrowed, StateClosed},
	StateBorrowed:  {StateReturned},
	StateReturned:  {StateClosed},
	StateClosed:    {},
}

// GiveawayStateTransitions is the legal give-away-lifecycle transition table.
// Mirrors GIVEAWAY_STATE_TRANSITIONS in yardius-contract/src/lib/giveaway-state.ts.
var GiveawayStateTransitions = StateTransitionTable{
	StateAvailable:   {StateClaimed, StateClosed},
	StateClaimed:     {StateTransferred, StateClosed},
	StateTransferred: {StateClosed},
	StateClosed:      {},
}

// StatesFor returns the closed state set of the given listing type.
func StatesFor(t ListingType) []ListingState {
	switch t {
	case ListingTypeBorrow:
		return BorrowStates
	case ListingTypeGiveaway:
		return GiveawayStates
	}
	return nil
}

// TransitionsFor returns the transition table of the given listing type.
func TransitionsFor(t ListingType) StateTransitionTable {
	switch t {
	case ListingTypeBorrow:
		return BorrowStateTransitions
	case ListingTypeGiveaway:
		return GiveawayStateTransitions
	}
	return nil
}

// CanTransition reports whether `from → to` is a legal transition per the
// given table. A state never legally "transitions" to itself — staying put is
// the absence of a transition, not a transition.
//
// Mirrors canTransition in yardius-contract/src/lib/state-transitions.ts.
func CanTransition(table StateTransitionTable, from, to ListingState) bool {
	return slices.Contains(table[from], to)
}

// IsOpenState reports whether a listing in this state is OPEN. An asset has
// at most one open Listing at a time; `closed` is the single terminal state
// of both lifecycles.
func IsOpenState(s ListingState) bool {
	return s != StateClosed
}

// autoCloseStates are the states whose `→ closed` transition is the
// immediate, automatic close that ends a completed lifecycle — NOT an
// owner-cancel. Cancel is only legal from states that may move to `closed`
// AND are not auto-closing.
var autoCloseStates = []ListingState{StateReturned, StateTransferred}

// IsCancellable reports whether an owner may cancel a listing of type t in
// state s: allowed while the listing is open and before `borrowed` /
// `transferred` (per REQ owner-cancel). Derived from the transition tables:
// borrow → {available, requested, approved}; giveaway → {available, claimed}.
func IsCancellable(t ListingType, s ListingState) bool {
	return CanTransition(TransitionsFor(t), s, StateClosed) && !slices.Contains(autoCloseStates, s)
}

// ValidateListingState returns an error if s is not a valid state for a
// listing of type t.
func ValidateListingState(t ListingType, s ListingState) error {
	if s == "" {
		return validation.NewErrRecordIsMissingRequiredField("state")
	}
	states := StatesFor(t)
	if !slices.Contains(states, s) {
		return validation.NewErrBadRecordFieldValue("state",
			fmt.Sprintf("unknown state %q for listing type %q, expected one of %v", s, t, states))
	}
	return nil
}
