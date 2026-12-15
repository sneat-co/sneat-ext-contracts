package calendariusmodels

import (
	"cmp"
	"strings"
	"time"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

// SlotReservationHolderMaxBytes bounds a reservation holder (UTF-8 bytes).
const SlotReservationHolderMaxBytes = 200

// SlotReservation holds the half-open interval [StartsAt, StartsAt+Minutes)
// of Resource for Holder (an opaque consumer reference, e.g.
// "cmSessions/ab12"). It is stored on one occurrence of a recurring slot, but
// it blocks Resource everywhere: another holder's overlapping reservation of
// the same Resource on any happening or slot of the Space refuses it (see
// RecurringScheduleFacade.ReserveSlot for the exact scope).
//
// Identity: (Holder, RequestID) identifies a reservation within one
// occurrence. A repeat of the same pair with the same interval is a no-op; the
// same pair with another interval is a request ID conflict. A pair that was
// released stays used: reserving it again is a no-op that holds nothing, so a
// consumer uses a fresh request ID for every new attempt. One holder may hold
// several reservations under different request IDs, and its own reservations
// may overlap each other (a reschedule reserves the new interval before it
// releases the old one).
//
// A reservation lies on one local day: the occurrence's ORIGINAL local date
// in the slot's time zone. It starts and ends on that date and never crosses
// local midnight (an end at exactly the next local midnight is allowed).
type SlotReservation struct {
	// StartsAt is a whole-minute instant; providers store it in UTC.
	StartsAt time.Time
	Minutes  int
	// Resource is the Sneat linkage reference of what is held, e.g. a
	// Contactus contact {ExtID: "contactus", Collection: "contacts", ItemID:
	// "c_ana"}. It lives in the reservation's Space: an "@{spaceID}" suffix
	// and a SubPath are refused, so one item has exactly one spelling.
	Resource  coretypes.ItemRef
	Holder    string
	RequestID string
}

// End is the exclusive end of the reservation.
func (v SlotReservation) End() time.Time {
	return v.StartsAt.Add(time.Duration(v.Minutes) * time.Minute)
}

// Overlaps reports whether the half-open intervals of v and other intersect;
// adjacent intervals do not overlap.
func (v SlotReservation) Overlaps(other SlotReservation) bool {
	return v.StartsAt.Before(other.End()) && other.StartsAt.Before(v.End())
}

// Conflicts reports whether other blocks v: another holder's reservation of
// the same Resource whose interval overlaps v's.
func (v SlotReservation) Conflicts(other SlotReservation) bool {
	return v.Holder != other.Holder && v.Resource == other.Resource && v.Overlaps(other)
}

// SameInterval reports whether v and other cover exactly the same interval.
func (v SlotReservation) SameInterval(other SlotReservation) bool {
	return v.StartsAt.Equal(other.StartsAt) && v.Minutes == other.Minutes
}

// Validate rejects a malformed reservation. Every error wraps
// ErrInvalidRecurringRequest.
func (v SlotReservation) Validate() error {
	if v.StartsAt.IsZero() || v.StartsAt.Second() != 0 || v.StartsAt.Nanosecond() != 0 {
		return invalidRecurring("reservation startsAt must be a whole minute")
	}
	if v.Minutes <= 0 || v.Minutes > RecurringDurationMaxMinutes {
		return invalidRecurring("reservation minutes must be 1..%d", RecurringDurationMaxMinutes)
	}
	if err := ValidateSlotReservationResource(v.Resource); err != nil {
		return err
	}
	if err := ValidateSlotReservationHolder(v.Holder); err != nil {
		return err
	}
	return ValidateRecurringRequestID(v.RequestID)
}

// ValidateLocalDay checks that the reservation lies on localDate (YYYY-MM-DD)
// in loc: it starts on that local date, its last instant is on that local date
// too (a clock rolled back past midnight does not move it to the day before)
// and it ends no later than the next local midnight. Every error wraps
// ErrInvalidRecurringRequest.
func (v SlotReservation) ValidateLocalDay(localDate string, loc *time.Location) error {
	day, err := time.Parse(time.DateOnly, localDate)
	if err != nil {
		return invalidRecurring("localDate must be YYYY-MM-DD")
	}
	if got := v.StartsAt.In(loc).Format(time.DateOnly); got != localDate {
		return invalidRecurring("reservation starts on %s, not on %s in %s", got, localDate, loc)
	}
	if got := v.End().Add(-time.Nanosecond).In(loc).Format(time.DateOnly); got != localDate {
		return invalidRecurring("reservation ends on %s, not on %s in %s", got, localDate, loc)
	}
	next := day.AddDate(0, 0, 1)
	if midnight := ResolveLocalTime(next.Year(), next.Month(), next.Day(), 0, 0, loc); v.End().After(midnight) {
		return invalidRecurring("reservation crosses local midnight of %s in %s", localDate, loc)
	}
	return nil
}

// CompareSlotReservations orders reservations by StartsAt, then Holder, then
// RequestID (for slices.SortFunc); providers list reservations in this order.
func CompareSlotReservations(a, b SlotReservation) int {
	if c := a.StartsAt.Compare(b.StartsAt); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Holder, b.Holder); c != 0 {
		return c
	}
	return cmp.Compare(a.RequestID, b.RequestID)
}

// ValidateSlotReservationResource validates a reservation resource: a valid
// linkage item reference in the reservation's own Space, without an
// "@{spaceID}" suffix or a SubPath.
func ValidateSlotReservationResource(resource coretypes.ItemRef) error {
	if err := resource.Validate(); err != nil {
		return invalidRecurring("reservation resource: %v", err)
	}
	if resource.SubPath != "" {
		return invalidRecurring("reservation resource must reference a whole item, not a subPath")
	}
	if strings.Contains(resource.ItemID, coretypes.SpaceItemIDSeparator) {
		return invalidRecurring("reservation resource must be in the reservation's Space: itemID %q has an @spaceID suffix", resource.ItemID)
	}
	return nil
}

// ValidateSlotReservationHolder validates a reservation holder reference.
func ValidateSlotReservationHolder(holder string) error {
	if holder == "" || strings.TrimSpace(holder) != holder || len(holder) > SlotReservationHolderMaxBytes {
		return invalidRecurring("reservation holder is required, without surrounding spaces, and at most %d bytes", SlotReservationHolderMaxBytes)
	}
	return nil
}
