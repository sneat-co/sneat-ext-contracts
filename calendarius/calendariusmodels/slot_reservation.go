package calendariusmodels

import (
	"cmp"
	"strings"
	"time"
)

// SlotReservationHolderMaxBytes bounds a reservation holder (UTF-8 bytes).
const SlotReservationHolderMaxBytes = 200

// SlotReservation holds the half-open interval [StartsAt, StartsAt+Minutes)
// of one occurrence of a recurring slot for Holder (an opaque consumer
// reference, e.g. "cmSessions/ab12").
//
// Identity: (Holder, RequestID) identifies a reservation within one
// occurrence. A repeat of the same pair with the same interval is a no-op; the
// same pair with another interval is a request ID conflict. One holder may
// hold several reservations under different request IDs, and its own
// reservations may overlap each other (a reschedule reserves the new interval
// before it releases the old one); only another holder's overlap refuses a
// reservation.
//
// A reservation lies on one local day: the occurrence's ORIGINAL local date
// in the slot's time zone. It never crosses local midnight (an end at exactly
// the next local midnight is allowed).
type SlotReservation struct {
	// StartsAt is a whole-minute instant; providers store it in UTC.
	StartsAt  time.Time
	Minutes   int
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
	if err := ValidateSlotReservationHolder(v.Holder); err != nil {
		return err
	}
	return ValidateRecurringRequestID(v.RequestID)
}

// ValidateLocalDay checks that the reservation lies on localDate (YYYY-MM-DD)
// in loc: it starts on that local date and ends no later than the next local
// midnight. Every error wraps ErrInvalidRecurringRequest.
func (v SlotReservation) ValidateLocalDay(localDate string, loc *time.Location) error {
	day, err := time.Parse(time.DateOnly, localDate)
	if err != nil {
		return invalidRecurring("localDate must be YYYY-MM-DD")
	}
	if got := v.StartsAt.In(loc).Format(time.DateOnly); got != localDate {
		return invalidRecurring("reservation starts on %s, not on %s in %s", got, localDate, loc)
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

// ValidateSlotReservationHolder validates a reservation holder reference.
func ValidateSlotReservationHolder(holder string) error {
	if holder == "" || strings.TrimSpace(holder) != holder || len(holder) > SlotReservationHolderMaxBytes {
		return invalidRecurring("reservation holder is required, without surrounding spaces, and at most %d bytes", SlotReservationHolderMaxBytes)
	}
	return nil
}
