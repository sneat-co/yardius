package facade4yardius

import "errors"

// ErrListingNotAwaitingHandover is returned when ConfirmHandover is attempted
// on a listing that is not `approved` (REQ borrow-lifecycle: handover is only
// legal once a request has been approved and before any other requests can
// interleave).
var ErrListingNotAwaitingHandover = errors.New("listing is not awaiting handover")

// ErrListingNotAwaitingReturn is returned when ConfirmReturn is attempted on
// a listing that is not `borrowed` (REQ borrow-lifecycle: return is only
// legal once the asset has actually been handed over).
var ErrListingNotAwaitingReturn = errors.New("listing is not awaiting return")
