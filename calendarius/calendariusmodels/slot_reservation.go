package calendariusmodels

import (
	"cmp"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	// SlotReservationResourceModule and SlotReservationResourceCollection
	// name what a reservation may hold: a Contactus contact.
	SlotReservationResourceModule     = "contactus"
	SlotReservationResourceCollection = "contacts"
	// SlotReservationRefPartMaxBytes bounds each part (module, collection,
	// itemID) of a reservation's Resource and Holder.
	SlotReservationRefPartMaxBytes = 64
	// SlotReservationRequestIDMaxBytes bounds a reservation's request ID,
	// below RecurringRequestIDMaxBytes so a day's reservations stay small.
	SlotReservationRequestIDMaxBytes = 100
	// SlotReservationsPerDayMax caps the live reservations (SlotReservation.
	// LiveAt) of one Space on one local date: all happenings and slots of that
	// date together, stored on the Space's calendar day record. Expired
	// leases do not count. A provider also refuses new holds once the record
	// reaches storage budgets of its own (facade4calendarius
	// .ErrDayReservationCapacity; Calendarius: document size and index
	// entries). Releases and confirmations of live leases are never refused
	// for capacity, and neither grows the record (a confirm drops
	// ExpiresAt); a confirm of an expired lease is checked as a new hold,
	// capacity included (ErrSlotReservationExpired). What the budget
	// bounds is what holds add: the ordinary calendar data on the same
	// record (cancellations, time changes and their request IDs) is not
	// bounded by this contract and can fill a record by itself, so a
	// provider leaves headroom for ordinary writes after the last accepted
	// hold but cannot promise that they always fit.
	//
	// Consequences for consumers: one Space holds at most 200 intervals per
	// local date across every consumer and happening, so a consumer that
	// needs more must spread its holds over more Spaces; and the holds are
	// part of the day record every member's calendar reads (Calendarius'
	// calendar UI watches it), so each hold adds to what every member
	// downloads for that date.
	SlotReservationsPerDayMax = 200
	// SlotReservationHoldMin and SlotReservationHoldMax bound the lease a
	// ReserveSlot takes (ValidateSlotReservationHold). The consumer chooses
	// the duration (see SlotReservationsFacade.ReserveSlot for checkout
	// guidance).
	SlotReservationHoldMin = time.Minute
	SlotReservationHoldMax = 24 * time.Hour
	// SlotReservationLeaseIDMaxBytes bounds a lease ID
	// (ValidateSlotReservationLeaseID).
	SlotReservationLeaseIDMaxBytes = 64
	// SlotReservationTimePrecision is the precision of the instants a
	// provider stores and returns (Firestore keeps microseconds): ExpiresAt
	// is truncated to it, so an acquired, replayed, confirmed or listed hold
	// carries the same value.
	SlotReservationTimePrecision = time.Microsecond
)

// SlotReservation holds the half-open interval [StartsAt, StartsAt+Minutes)
// of Resource for Holder. It is stored on one occurrence of a recurring slot,
// but it blocks Resource everywhere: another holder's overlapping reservation
// of the same Resource on any happening or slot of the Space refuses it (see
// SlotReservationsFacade.ReserveSlot for the exact scope).
//
// Leases: ReserveSlot stores a lease that lapses at ExpiresAt unless
// ConfirmSlotReservation makes it permanent first (ExpiresAt zero). From
// ExpiresAt on (now >= ExpiresAt) an unconfirmed hold is expired: it blocks
// nothing, counts toward no capacity and is not listed, whether or not the
// provider has removed it from storage yet. A provider removes expired
// leases lazily: in its reservation writes to the occurrence's own day
// record, and it may do so in any other write to that record (e.g.
// cancelling or changing an occurrence); a new hold also removes every
// expired lease that would conflict with it on the other day records it
// reads (ReserveSlot), and only those there, so no two conflicting holds
// are ever stored at once. Nothing depends on a cleanup task. Trade-off:
// confirming an expired lease is best effort and fails once any such write
// removed it.
//
// Identity: every acquisition gets a LeaseID, which the provider generates
// (unique, unguessable) and ReserveSlot returns; ConfirmSlotReservation and
// ReleaseSlotReservation quote it, and act only on the hold acquired under
// it. (Holder, RequestID) identifies a reservation within one occurrence
// while it is live: a repeat of the same pair with the same interval and
// Resource (SameHold) is a replay and returns the stored hold with its
// LeaseID; the same pair with another interval or Resource is a request ID
// conflict. Nothing else is remembered once a hold is released or expired:
// a reserve of the pair after that is a new request and takes a new lease
// under a new LeaseID, which no command quoting the old LeaseID can confirm
// or release, so unless something acts on the new LeaseID it lapses. One
// holder may hold several reservations under different request IDs, and its own
// reservations may overlap each other (a reschedule reserves the new
// interval before it releases the old one).
//
// A reservation lies on one local day: the occurrence's ORIGINAL local date
// in the slot's time zone. Every instant of it is on that date, even across a
// clock change (an end at exactly the next local midnight is allowed). So an
// occurrence rescheduled to another date cannot be reserved on its new date,
// and the part of an overnight slot after local midnight cannot be reserved
// (SlotReservationsFacade.ReserveSlot); lifting either is a contract change.
//
// Visibility: reservations are stored on the Space's calendar day records,
// which every member of the Space can read. Holder, Resource, RequestID and
// the interval must not carry anything members may not see.
type SlotReservation struct {
	// StartsAt is a whole-minute instant; providers store it in UTC.
	StartsAt time.Time
	Minutes  int
	// Resource is the Sneat linkage reference of the Contactus contact held,
	// e.g. {ExtID: "contactus", Collection: "contacts", ItemID: "c_ana"}. The
	// contact is in the reservation's Space: an "@{spaceID}" suffix and a
	// SubPath are refused, so one contact has exactly one spelling. Whether
	// the contact exists and is not deleted is checked by the provider
	// (SlotReservationsFacade.ReserveSlot), not by Validate.
	Resource coretypes.ItemRef
	// Holder is the Sneat linkage reference of what holds the interval, in
	// the reservation's Space, e.g. {ExtID: "commitius", Collection:
	// "orders", ItemID: "o_ab12"} or {ExtID: "chess-raiders", Collection:
	// "sessions", ItemID: "cm-personal-a1b2c3d4e5f60708"}. Each consumer
	// defines how its own records map onto a holder: a stable reference
	// that coretypes.ItemRef.Validate accepts, with each part 1..64 bytes of
	// UTF-8 without whitespace, control characters, ':', '@' or '/'
	// (ValidateSlotReservationHolder). Two holders are the same only when all
	// three parts are equal, so products that own their holders' module never
	// share a holder by accident.
	Holder    coretypes.ItemRef
	RequestID string
	// ExpiresAt is when an unconfirmed hold (a lease) lapses; zero for a
	// confirmed hold. The provider sets it from its own clock, inside the
	// write, as that time plus the requested hold duration, in UTC and
	// truncated to SlotReservationTimePrecision; it is ignored on input
	// (ReserveSlot) and by SameHold.
	ExpiresAt time.Time
	// LeaseID identifies the acquisition (ValidateSlotReservationLeaseID):
	// the provider generates it when ReserveSlot acquires the hold, keeps it
	// once confirmed, and returns it on every replay. It is ignored on input
	// (ReserveSlot) and by SameHold. It is stored on the member-readable day
	// record, so it distinguishes acquisitions; it is not a secret and not
	// an authorisation.
	LeaseID string
}

// Confirmed reports whether the hold is permanent (ExpiresAt zero).
func (v SlotReservation) Confirmed() bool {
	return v.ExpiresAt.IsZero()
}

// LiveAt reports whether the hold blocks at now: it is confirmed, or its
// lease has not lapsed yet (now before ExpiresAt).
func (v SlotReservation) LiveAt(now time.Time) bool {
	return v.Confirmed() || now.Before(v.ExpiresAt)
}

// ValidateSlotReservationLeaseID validates a lease ID quoted to
// ConfirmSlotReservation or ReleaseSlotReservation, or stored by a
// provider: 1..SlotReservationLeaseIDMaxBytes of ASCII [A-Za-z0-9_-].
// Errors wrap ErrInvalidRecurringRequest.
func ValidateSlotReservationLeaseID(leaseID string) error {
	if leaseID == "" || len(leaseID) > SlotReservationLeaseIDMaxBytes {
		return invalidRecurring("reservation leaseID must be 1..%d bytes", SlotReservationLeaseIDMaxBytes)
	}
	for i := 0; i < len(leaseID); i++ {
		if c := leaseID[i]; c != '_' && c != '-' && (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return invalidRecurring("reservation leaseID must be ASCII letters, digits, '_' or '-'")
		}
	}
	return nil
}

// SlotReservationExpiresAt is the ExpiresAt of a lease of hold taken at
// now: now+hold in UTC, truncated to SlotReservationTimePrecision.
func SlotReservationExpiresAt(now time.Time, hold time.Duration) time.Time {
	return now.Add(hold).UTC().Truncate(SlotReservationTimePrecision)
}

// ValidateSlotReservationHold validates the lease duration a ReserveSlot
// asks for: SlotReservationHoldMin..SlotReservationHoldMax. Errors wrap
// ErrInvalidRecurringRequest.
func ValidateSlotReservationHold(hold time.Duration) error {
	if hold < SlotReservationHoldMin || hold > SlotReservationHoldMax {
		return invalidRecurring("reservation hold must be %s..%s, got %s", SlotReservationHoldMin, SlotReservationHoldMax, hold)
	}
	return nil
}

// End is the exclusive end of the reservation.
func (v SlotReservation) End() time.Time {
	return v.StartsAt.Add(time.Duration(v.Minutes) * time.Minute)
}

// Overlaps reports whether the half-open intervals of v and other intersect;
// adjacent intervals do not overlap, and an empty interval (Minutes <= 0)
// overlaps nothing.
func (v SlotReservation) Overlaps(other SlotReservation) bool {
	return v.Minutes > 0 && other.Minutes > 0 && v.StartsAt.Before(other.End()) && other.StartsAt.Before(v.End())
}

// Conflicts reports whether other blocks v: another holder's reservation of
// the same Resource whose interval overlaps v's.
func (v SlotReservation) Conflicts(other SlotReservation) bool {
	return v.Holder != other.Holder && v.Resource == other.Resource && v.Overlaps(other)
}

// SlotReservationConflict finds two reservations in reservations where one
// blocks the other (Conflicts), in O(n log n). Per Resource, sorted by
// StartsAt, it keeps the reservation with the latest end so far. While no
// conflict is found, reservations of different holders do not overlap, so
// another holder's reservation that ends after r starts is that latest one:
// any other ended before the latest started. A holder overlapping only its
// own reservations is no conflict, and neither is an empty interval
// (Minutes <= 0), which overlaps nothing.
func SlotReservationConflict(reservations []SlotReservation) (a, b SlotReservation, found bool) {
	byResource := make(map[coretypes.ItemRef][]SlotReservation)
	for _, r := range reservations {
		if r.Minutes > 0 {
			byResource[r.Resource] = append(byResource[r.Resource], r)
		}
	}
	for _, group := range byResource {
		slices.SortFunc(group, func(x, y SlotReservation) int { return x.StartsAt.Compare(y.StartsAt) })
		latest := group[0]
		for _, r := range group[1:] {
			if latest.Holder != r.Holder && latest.End().After(r.StartsAt) {
				return latest, r, true
			}
			if r.End().After(latest.End()) {
				latest = r
			}
		}
	}
	return a, b, false
}

// SameInterval reports whether v and other cover exactly the same interval.
func (v SlotReservation) SameInterval(other SlotReservation) bool {
	return v.StartsAt.Equal(other.StartsAt) && v.Minutes == other.Minutes
}

// SameHold reports whether other holds the same Resource over the same
// interval as v (ExpiresAt and LeaseID are ignored): a repeat of a live
// reservation with SameHold is a replay.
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
	return ValidateSlotReservationRequestID(v.RequestID)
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
//
// It checks Minutes itself (1..RecurringDurationMaxMinutes) and refuses a
// zero StartsAt, so an empty or unset interval is never on a date. Because the whole interval must be on
// localDate, the part of an overnight slot after local midnight and an
// occurrence rescheduled to another date are refused.
func (v SlotReservation) ValidateLocalDay(localDate string, loc *time.Location) error {
	if loc == nil {
		return invalidRecurring("a time zone is required")
	}
	if v.Minutes <= 0 || v.Minutes > RecurringDurationMaxMinutes {
		return invalidRecurring("reservation minutes must be 1..%d", RecurringDurationMaxMinutes)
	}
	if v.StartsAt.IsZero() {
		return invalidRecurring("reservation startsAt is required")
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

// CompareSlotReservations orders reservations by StartsAt, then Holder
// (module, collection, itemID), then RequestID (for slices.SortFunc).
func CompareSlotReservations(a, b SlotReservation) int {
	if c := a.StartsAt.Compare(b.StartsAt); c != 0 {
		return c
	}
	if c := CompareItemRefs(a.Holder, b.Holder); c != 0 {
		return c
	}
	return cmp.Compare(a.RequestID, b.RequestID)
}

// CompareItemRefs orders linkage references by module, collection, itemID,
// then SubPath.
func CompareItemRefs(a, b coretypes.ItemRef) int {
	return cmp.Or(
		cmp.Compare(a.ExtID, b.ExtID),
		cmp.Compare(a.Collection, b.Collection),
		cmp.Compare(a.ItemID, b.ItemID),
		cmp.Compare(a.SubPath, b.SubPath),
	)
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
	return validateSlotReservationRef("resource", resource, isRefPart, "1..%d ASCII letters, digits or underscores")
}

// ValidateSlotReservationHolder validates a reservation holder: a whole item
// (no SubPath) of the reservation's own Space whose module, collection and itemID are each 1..64 bytes of valid
// UTF-8 without whitespace, control characters, ':', '@' (so no
// "@{spaceID}" suffix) or '/'. Hyphens,
// e.g. "chess-raiders" or "cm-personal-a1b2c3d4e5f60708", are allowed.
//
// Every holder it accepts passes coretypes.ItemRef.Validate too.
func ValidateSlotReservationHolder(holder coretypes.ItemRef) error {
	return validateSlotReservationRef("holder", holder, isHolderPart,
		"1..%d bytes of UTF-8 without whitespace, control characters, ':', '@' or '/'")
}

func validateSlotReservationRef(refName string, ref coretypes.ItemRef, isPart func(string) bool, rule string) error {
	for _, part := range [3][2]string{{"module", string(ref.ExtID)}, {"collection", ref.Collection}, {"itemID", ref.ItemID}} {
		if name, value := part[0], part[1]; !isPart(value) {
			return invalidRecurring("reservation %s %s must be "+rule+
				" (an item of the reservation's Space, no @spaceID suffix), got %q", refName, name, SlotReservationRefPartMaxBytes, value)
		}
	}
	if ref.SubPath != "" {
		return invalidRecurring("reservation %s must reference a whole item, not a subPath", refName)
	}
	return nil
}

// ValidateSlotReservationRequestID validates a reservation's request ID:
// a recurring request ID (ValidateRecurringRequestID) of at most
// SlotReservationRequestIDMaxBytes.
func ValidateSlotReservationRequestID(requestID string) error {
	if len(requestID) > SlotReservationRequestIDMaxBytes {
		return invalidRecurring("reservation requestID must be at most %d bytes", SlotReservationRequestIDMaxBytes)
	}
	return ValidateRecurringRequestID(requestID)
}

// isRefPart reports whether part is 1..SlotReservationRefPartMaxBytes of
// ASCII [A-Za-z0-9_].
func isRefPart(part string) bool {
	if part == "" || len(part) > SlotReservationRefPartMaxBytes {
		return false
	}
	for i := 0; i < len(part); i++ {
		if c := part[i]; c != '_' && (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return false
		}
	}
	return true
}

// isHolderPart reports whether part is 1..SlotReservationRefPartMaxBytes of
// valid UTF-8 without whitespace, control characters, ':', '@' or '/'.
func isHolderPart(part string) bool {
	if part == "" || len(part) > SlotReservationRefPartMaxBytes || !utf8.ValidString(part) {
		return false
	}
	for _, r := range part {
		if r == ':' || r == '@' || r == '/' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// SlotReservationDisposition is what ReserveSlot or ConfirmSlotReservation
// did.
type SlotReservationDisposition string

const (
	// SlotReservationAcquired: ReserveSlot stored a new lease.
	SlotReservationAcquired SlotReservationDisposition = "acquired"
	// SlotReservationReplayed: the same hold was already live (ReserveSlot),
	// or already confirmed (ConfirmSlotReservation); nothing changed, and a
	// replay does not extend a lease.
	SlotReservationReplayed SlotReservationDisposition = "replayed"
	// SlotReservationConfirmed: ConfirmSlotReservation made the hold
	// permanent.
	SlotReservationConfirmed SlotReservationDisposition = "confirmed"
)

// SlotReservationMutation is the result of ReserveSlot and
// ConfirmSlotReservation: what was done and the hold as now stored, with
// StartsAt in UTC, ExpiresAt set for a lease (zero once confirmed) and its
// LeaseID.
type SlotReservationMutation struct {
	Disposition SlotReservationDisposition
	Reservation SlotReservation
}

// SlotReleaseDisposition is what ReleaseSlotReservation did.
type SlotReleaseDisposition string

const (
	// SlotReleaseRemoved: a hold, confirmed or not, was stored under
	// (Holder, RequestID) with the quoted LeaseID and is removed.
	SlotReleaseRemoved SlotReleaseDisposition = "removed"
	// SlotReleaseAbsent: nothing was stored under the pair with the quoted
	// LeaseID (nothing at all, or another acquisition's hold, which stays);
	// nothing changed. After a lease expired either answer is possible,
	// depending on whether the provider already removed it.
	SlotReleaseAbsent SlotReleaseDisposition = "absent"
)

// SlotReleaseMutation is the result of ReleaseSlotReservation.
type SlotReleaseMutation struct {
	Disposition SlotReleaseDisposition
}

// SlotReservationListMaxRange bounds the [From, To) range of one
// ListSlotReservations call.
const SlotReservationListMaxRange = 31 * 24 * time.Hour

// SlotReservationQuery selects the reservations whose interval overlaps
// [From, To), optionally only those of one Resource and/or one Happening
// (zero values match all).
type SlotReservationQuery struct {
	From, To    time.Time
	Resource    coretypes.ItemRef
	HappeningID string
}

// Validate rejects a malformed query. Every error wraps
// ErrInvalidRecurringRequest.
func (v SlotReservationQuery) Validate() error {
	if !v.From.Before(v.To) || v.To.Sub(v.From) > SlotReservationListMaxRange {
		return invalidRecurring("reservation query needs From before To, at most %s apart", SlotReservationListMaxRange)
	}
	if from, last := v.From.UTC(), v.To.UTC().Add(-time.Nanosecond); from.Year() < 1 || last.Year() > 9999 {
		return invalidRecurring("reservation query must lie in UTC years 0001..9999")
	}
	if v.Resource != (coretypes.ItemRef{}) {
		if err := ValidateSlotReservationResource(v.Resource); err != nil {
			return err
		}
	}
	if v.HappeningID != "" {
		return ValidateRecurringHappeningID(v.HappeningID)
	}
	return nil
}

// Matches reports whether the reservation r of happeningID is selected.
func (v SlotReservationQuery) Matches(happeningID string, r SlotReservation) bool {
	return r.StartsAt.Before(v.To) && v.From.Before(r.End()) &&
		(v.Resource == coretypes.ItemRef{} || v.Resource == r.Resource) &&
		(v.HappeningID == "" || v.HappeningID == happeningID)
}

// OccurrenceSlotReservation is a live reservation with the occurrence it is
// stored on.
type OccurrenceSlotReservation struct {
	HappeningID string
	SlotID      string
	LocalDate   string // YYYY-MM-DD, the occurrence's original local date
	Reservation SlotReservation
}

// CompareOccurrenceSlotReservations orders listed reservations by StartsAt,
// then HappeningID, SlotID, LocalDate, Holder and RequestID.
func CompareOccurrenceSlotReservations(a, b OccurrenceSlotReservation) int {
	return cmp.Or(
		a.Reservation.StartsAt.Compare(b.Reservation.StartsAt),
		cmp.Compare(a.HappeningID, b.HappeningID),
		cmp.Compare(a.SlotID, b.SlotID),
		cmp.Compare(a.LocalDate, b.LocalDate),
		CompareSlotReservations(a.Reservation, b.Reservation),
	)
}
