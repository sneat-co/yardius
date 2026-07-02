package dbo4yardius

import (
	"slices"
	"testing"
)

// TestBorrowStateTransitions_MirrorContract asserts the borrow transition
// table, state by state, against BORROW_STATE_TRANSITIONS in
// yardius-contract/src/lib/borrow-state.ts.
func TestBorrowStateTransitions_MirrorContract(t *testing.T) {
	want := StateTransitionTable{
		"available": {"requested", "closed"},
		"requested": {"approved", "available", "closed"},
		"approved":  {"borrowed", "closed"},
		"borrowed":  {"returned"},
		"returned":  {"closed"},
		"closed":    {},
	}
	assertTableEqual(t, "borrow", BorrowStateTransitions, want)
}

// TestGiveawayStateTransitions_MirrorContract asserts the give-away
// transition table against GIVEAWAY_STATE_TRANSITIONS in
// yardius-contract/src/lib/giveaway-state.ts.
func TestGiveawayStateTransitions_MirrorContract(t *testing.T) {
	want := StateTransitionTable{
		"available":   {"claimed", "closed"},
		"claimed":     {"transferred", "closed"},
		"transferred": {"closed"},
		"closed":      {},
	}
	assertTableEqual(t, "giveaway", GiveawayStateTransitions, want)
}

func assertTableEqual(t *testing.T, lifecycle string, got, want StateTransitionTable) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s table has %d states, want %d", lifecycle, len(got), len(want))
	}
	for from, wantTo := range want {
		if gotTo := got[from]; !slices.Equal(gotTo, wantTo) {
			t.Errorf("%s transitions from %q = %v, want %v", lifecycle, from, gotTo, wantTo)
		}
	}
}

func TestCanTransition(t *testing.T) {
	if !CanTransition(BorrowStateTransitions, StateAvailable, StateRequested) {
		t.Error("available → requested must be legal for borrow")
	}
	if CanTransition(BorrowStateTransitions, StateBorrowed, StateClosed) {
		t.Error("borrowed → closed must NOT be legal (returned is its only exit)")
	}
	// A state never legally "transitions" to itself.
	if CanTransition(GiveawayStateTransitions, StateClaimed, StateClaimed) {
		t.Error("claimed → claimed must NOT be a transition (staying put is the absence of one)")
	}
	if CanTransition(GiveawayStateTransitions, StateClosed, StateAvailable) {
		t.Error("closed is terminal: no transitions out")
	}
}

// TestIsCancellable_Matrix pins cancel to "open and before
// borrowed/transferred" (REQ owner-cancel) for every state of both lifecycles.
func TestIsCancellable_Matrix(t *testing.T) {
	for _, tc := range []struct {
		listingType ListingType
		state       ListingState
		want        bool
	}{
		{ListingTypeBorrow, StateAvailable, true},
		{ListingTypeBorrow, StateRequested, true},
		{ListingTypeBorrow, StateApproved, true},
		{ListingTypeBorrow, StateBorrowed, false},
		{ListingTypeBorrow, StateReturned, false},
		{ListingTypeBorrow, StateClosed, false},
		{ListingTypeGiveaway, StateAvailable, true},
		{ListingTypeGiveaway, StateClaimed, true},
		{ListingTypeGiveaway, StateTransferred, false},
		{ListingTypeGiveaway, StateClosed, false},
	} {
		if got := IsCancellable(tc.listingType, tc.state); got != tc.want {
			t.Errorf("IsCancellable(%s, %s) = %v, want %v", tc.listingType, tc.state, got, tc.want)
		}
	}
}

func TestValidateListingState(t *testing.T) {
	for _, state := range BorrowStates {
		if err := ValidateListingState(ListingTypeBorrow, state); err != nil {
			t.Errorf("ValidateListingState(borrow, %q) = %v, want nil", state, err)
		}
	}
	for _, state := range GiveawayStates {
		if err := ValidateListingState(ListingTypeGiveaway, state); err != nil {
			t.Errorf("ValidateListingState(giveaway, %q) = %v, want nil", state, err)
		}
	}
	for name, tc := range map[string]struct {
		listingType ListingType
		state       ListingState
	}{
		"missing state":              {ListingTypeBorrow, ""},
		"unknown state":              {ListingTypeBorrow, "paused"},
		"giveaway state on a borrow": {ListingTypeBorrow, StateClaimed},
		"borrow state on a giveaway": {ListingTypeGiveaway, StateRequested},
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateListingState(tc.listingType, tc.state); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}

func TestValidateListingType(t *testing.T) {
	for _, v := range ListingTypes {
		if err := ValidateListingType(v); err != nil {
			t.Errorf("ValidateListingType(%q) = %v, want nil", v, err)
		}
	}
	for _, v := range []ListingType{"", "sell", "swap", "reserve"} {
		if err := ValidateListingType(v); err == nil {
			t.Errorf("ValidateListingType(%q) = nil, want an error", v)
		}
	}
}
