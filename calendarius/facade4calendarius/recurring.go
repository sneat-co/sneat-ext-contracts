package facade4calendarius

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

// RecurringHappeningsFacade exposes recurring calendar behavior without
// leaking Calendarius DBOs, slot schemas or recurrence implementation types.
type RecurringHappeningsFacade interface {
	// ListActiveRecurring lists active recurring happenings of a kind across
	// every Space (trusted host use only).
	ListActiveRecurring(ctx context.Context, kind string) ([]calendariusmodels.RecurringHappening, error)
	GetRecurring(ctx context.Context, spaceID, happeningID string) (calendariusmodels.RecurringHappening, error)
	SetExtensionData(ctx context.Context, spaceID, happeningID, extensionID string, data json.RawMessage) error
	// ExpandOccurrences returns the occurrences whose effective start is in
	// [from, to), ordered by effective start then slot ID. Each slot is
	// expanded in its own stored IANA time zone; timezone is only a fallback
	// for legacy slots without one (empty = UTC). An invalid stored or
	// fallback zone is an error, never a silent UTC. Per-date adjustments are
	// honoured: cancelled occurrences are returned with Cancelled=true, and
	// rescheduled ones carry their moved Start/End with Rescheduled=true. A
	// stored per-date move further than
	// calendariusmodels.OccurrenceRescheduleMaxShift keeps the original date
	// with the adjusted time, so an occurrence never silently disappears.
	// Wall-clock times are kept across DST changes; a time in a DST gap moves
	// forward and an ambiguous time takes the earlier instant
	// (calendariusmodels.ResolveLocalTime).
	ExpandOccurrences(ctx context.Context, spaceID, happeningID, timezone string, from, to time.Time) ([]calendariusmodels.Occurrence, error)
}

var (
	// ErrRecurringHappeningNotFound is returned when a mutation targets a
	// Happening (or slot) that does not exist or is not recurring.
	ErrRecurringHappeningNotFound = errors.New("recurring happening not found")
	// ErrRecurringHappeningClosed is returned when an occurrence mutation
	// targets a cancelled or deleted recurring Happening.
	ErrRecurringHappeningClosed = errors.New("recurring happening is closed")
	// ErrOccurrenceNotFound is returned when the (slot, local date) pair is
	// not an occurrence produced by the recurrence rule.
	ErrOccurrenceNotFound = errors.New("occurrence not found")
	// ErrSlotTaken is returned when a reservation overlaps another holder's
	// reservation of the same contact (resource), on any happening, slot or
	// nearby local date.
	ErrSlotTaken = errors.New("slot is taken")
)

// RecurringScheduleFacade creates and mutates recurring weekly Happenings
// (group/personal schedules, availability windows). It embeds the read side.
//
// userID is the acting principal; providers authorize it against spaceID
// before revealing or mutating anything (facade.ErrUnauthorized-compatible
// errors are mapped to ErrEventHappeningUnauthorized); a blank userID is
// such an error, never a panic. Validation failures wrap
// calendariusmodels.ErrInvalidRecurringRequest.
//
// Idempotency: CreateRecurringHappening derives the Happening ID from
// (spaceID, RequestID) and stores the payload fingerprint, so a replay returns
// Disposition=reused and a different payload returns ErrRequestIDConflict.
// For CancelOccurrence/RescheduleOccurrence providers record the applied
// request IDs per occurrence, and for SetParticipants per Happening (at least
// the last calendariusmodels.RecurringRequestIDHistoryMin): a request whose
// ID was already applied there is a no-op, even after later requests, so a
// late retry never undoes a newer change. CancelHappening is terminal; a
// replay is a no-op.
type RecurringScheduleFacade interface {
	RecurringHappeningsFacade

	CreateRecurringHappening(
		ctx context.Context,
		userID, spaceID string,
		request calendariusmodels.CreateRecurringHappeningRequest,
	) (calendariusmodels.RecurringHappeningMutation, error)

	// CancelOccurrence cancels one occurrence identified by its ORIGINAL local
	// date in the slot's time zone.
	CancelOccurrence(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate, reason, requestID string,
	) error

	// RescheduleOccurrence moves one occurrence (identified by its original
	// local date) to newStart, keeping its duration. The move is limited to
	// calendariusmodels.OccurrenceRescheduleMaxShift; rescheduling a cancelled
	// occurrence reinstates it at the new time. newStart is kept with minute
	// precision as local time in the slot's zone: an instant with seconds, or
	// the later instant of an ambiguous fall-back local time, is rejected with
	// ErrInvalidRecurringRequest (calendariusmodels.ValidateOccurrenceStart).
	RescheduleOccurrence(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		newStart time.Time,
		requestID string,
	) error

	// SetParticipants replaces the participant ID list.
	SetParticipants(
		ctx context.Context,
		userID, spaceID, happeningID string,
		participants []string,
		requestID string,
	) error

	// CancelHappening cancels the whole recurring Happening; already
	// cancelled is a no-op.
	CancelHappening(
		ctx context.Context,
		userID, spaceID, happeningID, reason, requestID string,
	) error

	// Deployment order: only call ReserveSlot once every running consumer
	// (for Sneat: every sneat-go revision) uses a provider release that keeps
	// reservations (for Calendarius: the calendarius/backend release that
	// ships slot reservations, or later). Never roll the consumer back below
	// that release while reservations exist: an older AdjustSlot rewrites the
	// day record and drops them.
	//
	// ReserveSlot holds reservation.Resource from reservation.StartsAt for
	// reservation.Minutes. The reservation is stored on one occurrence,
	// identified by its ORIGINAL local date in the slot's zone, and must lie
	// on that local date (calendariusmodels.SlotReservation.ValidateLocalDay).
	// A slot without a stored time zone is refused with
	// ErrInvalidRecurringRequest. The reservation is not required to lie
	// inside the occurrence's own window, and a cancelled occurrence can still
	// be reserved (callers check availability first).
	//
	// The Resource must be a Contactus contact of the Space
	// (calendariusmodels.ValidateSlotReservationResource) and must exist
	// there: a provider reads the contact's record (through the Contactus
	// contract's record envelope) in the same transaction and refuses a
	// missing contact with ErrInvalidRecurringRequest. Whether the contact may
	// be booked (e.g. is a mentor) is the caller's decision.
	//
	// Blocking is per resource: another holder's overlapping reservation of
	// the same Resource on ANY happening and slot stored on the Space's day
	// records for localDate-2 .. localDate+2 returns ErrSlotTaken. Day records
	// are keyed by each happening's own local date. Two overlapping
	// reservations share an instant t, and each lies wholly on its own local
	// date, so their dates are the dates of t in their zones; UTC offsets are
	// within (-24h, +24h) (tzdata's extremes are about -15:56 and +15:13, today
	// -12:00 and +14:00), so they differ by less than 48h and the dates by at
	// most 2 days. Those five records (fewer at the ends of the calendar) are
	// read and the reservation written in one transaction, so concurrent
	// reservations of one resource serialise.
	//
	// A repeat of (Holder, RequestID) with the same interval and Resource
	// (SlotReservation.SameHold) is a no-op; with another interval or Resource
	// it is ErrRequestIDConflict. A released (Holder, RequestID) stays
	// remembered on the occurrence (within the provider's applied request ID
	// history, at least calendariusmodels.RecurringRequestIDHistoryMin entries;
	// request IDs never start with RecurringRequestIDReservedPrefix, so these
	// records never collide with them) and reserving it again is a no-op that
	// holds nothing, so a late retry never resurrects a released hold. The
	// same holder may hold more intervals under other request IDs, overlapping
	// its own. A closed Happening returns ErrRecurringHappeningClosed.
	// Reservations are visible in ExpandOccurrences as
	// Occurrence.Reservations and do not change occurrence timing.
	ReserveSlot(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		reservation calendariusmodels.SlotReservation,
	) error

	// ReleaseSlotReservation removes holder's reservation made under
	// requestID from the occurrence (slotID, localDate) and remembers the pair
	// (see ReserveSlot). Releasing a reservation that does not exist is a
	// no-op. It reads the day record directly, so it works on a closed or
	// deleted Happening and on a slot or date that is no longer an occurrence:
	// a holder can always let go. Deleting a Happening does not remove its
	// reservations; they keep blocking their resources until released.
	ReleaseSlotReservation(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate, holder, requestID string,
	) error
}
