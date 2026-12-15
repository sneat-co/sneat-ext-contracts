package calendariusmodels

import (
	"cmp"
	"strings"
	"time"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	// SlotReservationHolderMaxBytes bounds a reservation holder (UTF-8 bytes).
	SlotReservationHolderMaxBytes = 200
	// SlotReservationResourceModule and SlotReservationResourceCollection
	// name what a reservation may hold: a Contactus contact.
	SlotReservationResourceModule     = "contactus"
	SlotReservationResourceCollection = "contacts"
)

// SlotReservation holds the half-open interval [StartsAt, StartsAt+Minutes)
// of Resource for Holder (an opaque consumer reference, e.g.
// "cmSessions/ab12"). It is stored on one occurrence of a recurring slot, but
// it blocks Resource everywhere: another holder's overlapping reservation of
// the same Resource on any happening or slot of the Space refuses it (see
// RecurringScheduleFacade.ReserveSlot for the exact scope).
//
// Identity: (Holder, RequestID) identifies a reservation within one
// occurrence. A repeat of the same pair with the same interval and Resource
// (SameHold) is a no-op; the same pair with another interval or Resource is a
// request ID conflict. A pair that was
// released stays used: reserving it again is a no-op that holds nothing, so a
// consumer uses a fresh request ID for every new attempt. One holder may hold
// several reservations under different request IDs, and its own reservations
// may overlap each other (a reschedule reserves the new interval before it
// releases the old one).
//
// A reservation lies on one local day: the occurrence's ORIGINAL local date
// in the slot's time zone. Every instant of it is on that date, even across a
// clock change (an end at exactly the next local midnight is allowed).
type SlotReservation struct {
	// StartsAt is a whole-minute instant; providers store it in UTC.
	StartsAt time.Time
	Minutes  int
	// Resource is the Sneat linkage reference of the Contactus contact held,
	// e.g. {ExtID: "contactus", Collection: "contacts", ItemID: "c_ana"}. The
	// contact is in the reservation's Space: an "@{spaceID}" suffix and a
	// SubPath are refused, so one contact has exactly one spelling. Whether
	// the contact exists is checked by the provider (RecurringScheduleFacade
	// .ReserveSlot), not by Validate.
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

// SameHold reports whether other holds the same Resource over the same
// interval as v: a repeat of a reservation with SameHold is a replay.
func (v SlotReservation) SameHold(other SlotReservation) bool {
	return v.SameInterval(other) && v.Resource == other.Resource
}

// Validate rejects a malformed reservation. Every error wraps
// ErrInvalidRecurringRequest.
func (v SlotReservation) Validate() error {
	// Checked in UTC: a whole minute in a zone with a seconds offset (e.g.
	// Dublin's LMT, -0:25:21) is not one in storage.
	if startsAt := v.StartsAt.UTC(); startsAt.IsZero() || startsAt.Second() != 0 || startsAt.Nanosecond() != 0 {
		return invalidRecurring("reservation startsAt must be a whole minute in UTC")
	}
	if v.Minutes <= 0 || v.Minutes > RecurringDurationMaxMinutes {
		return invalidRecurring("reservation minutes must be 1..%d", RecurringDurationMaxMinutes)
	}
	// Firestore timestamps cover UTC years 0001..9999.
	if first, last := v.StartsAt.UTC(), v.End().UTC().Add(-time.Nanosecond); first.Year() < 1 || last.Year() > 9999 {
		return invalidRecurring("reservation must lie in UTC years 0001..9999, got %s for %d minutes", first.Format(time.RFC3339), v.Minutes)
	}
	if err := ValidateSlotReservationResource(v.Resource); err != nil {
		return err
	}
	if err := ValidateSlotReservationHolder(v.Holder); err != nil {
		return err
	}
	return ValidateRecurringRequestID(v.RequestID)
}

// zoneBounds is time.Time.ZoneBounds, a seam for tests.
var zoneBounds = time.Time.ZoneBounds

// localDayWalkExtraSteps is what ValidateLocalDay allows beyond one step per
// minute of the reservation: real zone periods end at most a few times a day.
const localDayWalkExtraSteps = 8

// ValidateLocalDay checks that every instant of the reservation is on
// localDate (YYYY-MM-DD, years 0001..9999) in loc, so it neither starts nor
// ends on another date, and does not pass through another date in between
// when the clock changes (e.g. a rollback across midnight). Every error wraps
// ErrInvalidRecurringRequest, including a nil loc.
func (v SlotReservation) ValidateLocalDay(localDate string, loc *time.Location) error {
	if loc == nil {
		return invalidRecurring("a time zone is required")
	}
	day, err := time.Parse(time.DateOnly, localDate)
	if err != nil {
		return invalidRecurring("localDate must be YYYY-MM-DD")
	}
	if day.Year() < 1 {
		return invalidRecurring("localDate must be in years 0001..9999, got %s", localDate)
	}
	// Within one zone period the offset is fixed, so local time rises with
	// the instant: a period's part of the interval is on localDate exactly
	// when its first and last instants are. Walk the periods it spans; when a
	// toolchain reports a period end that does not move forward (Go before
	// 1.27.5 does around leap years), step one minute instead. A hard step
	// budget (one per minute plus localDayWalkExtraSteps) refuses whatever a
	// misbehaving zone source still makes too long, so the walk always ends.
	start, end := v.StartsAt.UTC(), v.End().UTC()
	budget := v.Minutes + localDayWalkExtraSteps
	for from := start; from.Before(end); budget-- {
		if budget == 0 {
			return invalidRecurring("reservation spans more zone periods than %d minutes can in %s", v.Minutes, loc)
		}
		to := end
		switch _, next := zoneBounds(from.In(loc)); {
		case next.IsZero() || !next.Before(end):
		case next.After(from):
			to = next
		default:
			if step := from.Add(time.Minute); step.Before(end) {
				to = step
			}
		}
		for _, t := range [2]time.Time{from, to.Add(-time.Nanosecond)} {
			if got := t.In(loc).Format(time.DateOnly); got != localDate {
				return invalidRecurring("reservation is on %s at %s, not on %s in %s",
					got, t.Format(time.RFC3339Nano), localDate, loc)
			}
		}
		from = to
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

// ValidateSlotReservationResource validates a reservation resource: a whole
// Contactus contact in the reservation's own Space, i.e. module "contactus",
// collection "contacts" and a contact ID of ASCII letters, digits and
// underscores (so no "@{spaceID}" suffix), without a SubPath.
func ValidateSlotReservationResource(resource coretypes.ItemRef) error {
	if resource.ExtID != SlotReservationResourceModule || resource.Collection != SlotReservationResourceCollection {
		return invalidRecurring("reservation resource must be a %s/%s item, got %s/%s",
			SlotReservationResourceModule, SlotReservationResourceCollection, resource.ExtID, resource.Collection)
	}
	if !isContactID(resource.ItemID) {
		return invalidRecurring("reservation resource itemID must be a contact ID in the reservation's Space"+
			" (ASCII letters, digits, underscores; no @spaceID suffix), got %q", resource.ItemID)
	}
	if resource.SubPath != "" {
		return invalidRecurring("reservation resource must reference a whole contact, not a subPath")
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

// isContactID reports whether id is non-empty ASCII [A-Za-z0-9_].
func isContactID(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		if c := id[i]; c != '_' && (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return false
		}
	}
	return true
}
