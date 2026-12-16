package facade4calendarius

import (
	"context"
	"errors"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

var (
	// ErrSlotTaken is returned when a reservation overlaps another holder's
	// reservation of the same contact (resource), on any happening, slot or
	// nearby local date.
	ErrSlotTaken = errors.New("slot is taken")
	// ErrOccurrenceCancelled is returned when a new reservation targets a
	// cancelled occurrence (cancelled on its own, by any representation the
	// provider keeps). Holds made before the cancellation stay until released
	// or, for leases, until they expire.
	ErrOccurrenceCancelled = errors.New("occurrence is cancelled")
	// ErrDayReservationCapacity is returned for a new hold when the Space
	// already holds calendariusmodels.SlotReservationsPerDayMax live
	// reservations on the occurrence's local date, or the provider's storage
	// for that date has reached a size budget the provider defines (it must
	// leave room for releasing and confirming every live hold and for
	// ordinary calendar writes). Releases are never refused for capacity.
	ErrDayReservationCapacity = errors.New("calendar day reservation capacity reached")
	// ErrSlotReservationExpired is returned by ConfirmSlotReservation when
	// the lease cannot be made permanent: it expired and its interval is no
	// longer free or its occurrence no longer takes new holds, or nothing is
	// stored under (holder, requestID) any more (released, or expired and
	// already removed). The consumer then gives up the booking (e.g. cancels
	// the card authorisation).
	ErrSlotReservationExpired = errors.New("slot reservation expired")
)

// SlotReservationsFacade holds intervals of Contactus contacts on occurrences
// of recurring Happenings (RecurringScheduleFacade). It is a capability of
// its own: a RecurringScheduleFacade provider need not implement it.
//
// userID is the acting principal and is authorized against spaceID as in
// RecurringScheduleFacade (a blank userID is ErrEventHappeningUnauthorized,
// never a panic). Every validation failure wraps
// calendariusmodels.ErrInvalidRecurringRequest, including a malformed spaceID
// (calendariusmodels.ValidateRecurringSpaceID) or happeningID
// (calendariusmodels.ValidateRecurringHappeningID).
//
// Visibility: reservations are stored on the Space's calendar day records,
// which every member of the Space can read, so holders, resources and request
// IDs must not carry anything members may not see.
//
// Deployment order: only call ReserveSlot once every running consumer (for
// Sneat: every sneat-go revision) uses a provider release that keeps
// reservations (for Calendarius: the calendarius/backend release that ships
// slot reservations, or later). Never roll the consumer back below that
// release while reservations exist: an older AdjustSlot rewrites the day
// record and drops them.
type SlotReservationsFacade interface {
	// ReserveSlot takes a lease on reservation.Resource from
	// reservation.StartsAt for reservation.Minutes for reservation.Holder,
	// lasting hold (calendariusmodels.ValidateSlotReservationHold: 1 minute
	// .. 24 hours, the consumer's choice). The provider sets ExpiresAt to its
	// own current time plus hold, inside the write, and ignores
	// reservation.ExpiresAt. Unless ConfirmSlotReservation makes it permanent
	// first, the lease expires at ExpiresAt and from then on blocks nothing
	// (calendariusmodels.SlotReservation.LiveAt).
	//
	// The reservation is stored on one occurrence, identified by its
	// ORIGINAL local date in the slot's zone, and must lie on that local
	// date (calendariusmodels.SlotReservation.ValidateLocalDay). A slot
	// without a stored time zone is refused with ErrInvalidRecurringRequest.
	// The reservation need not lie inside the occurrence's own window.
	//
	// Limits (lifting either is a contract change): because a hold must lie
	// on the occurrence's original local date, an occurrence rescheduled to
	// another date (RescheduleOccurrence) cannot be reserved on its new date,
	// and the part of an overnight slot after local midnight cannot be
	// reserved. Both are refused with ErrInvalidRecurringRequest (the new
	// date itself, when it is no occurrence, with ErrOccurrenceNotFound).
	//
	// Checks run in this order, all in one transaction, after the arguments
	// are validated and userID is authorized:
	//  1. Replay: a LIVE hold of (Holder, RequestID) on the occurrence's
	//     stored day record with the same interval and Resource
	//     (SlotReservation.SameHold) returns Disposition replayed and that
	//     hold, lease or confirmed, unchanged (a replay does not extend a
	//     lease); with another interval or Resource it is
	//     ErrRequestIDConflict. This depends only on localDate's day record:
	//     a provider answers it before it reads the Happening, any other day
	//     record or the contact, so neither the Happening's state nor an
	//     unreadable Happening or neighbouring record stops it.
	//  2. Otherwise the request is new, even when the pair was held before
	//     and has been released or has expired: nothing is remembered after
	//     a hold ends, so a late duplicate of a reserve takes a new lease
	//     that lapses unless confirmed. The Happening must exist
	//     (ErrRecurringHappeningNotFound) and not be closed
	//     (ErrRecurringHappeningClosed); then, against the CURRENT schedule,
	//     the slot must exist (ErrRecurringHappeningNotFound), localDate must
	//     be an occurrence of its recurrence rule (ErrOccurrenceNotFound) and
	//     the reservation must lie on it in the slot's current zone
	//     (ErrInvalidRecurringRequest); a cancelled occurrence returns
	//     ErrOccurrenceCancelled; a Resource that is not a contact of the
	//     Space, or whose contact record has status "deleted"
	//     (briefs4contactus.ContactStatusDeleted), returns
	//     ErrInvalidRecurringRequest (the provider reads the contact through
	//     the Contactus contract's record envelope; whether the contact may be
	//     booked, e.g. is a mentor, is the caller's decision); a full day
	//     returns ErrDayReservationCapacity; another holder's overlapping live
	//     reservation of the same Resource returns ErrSlotTaken. Otherwise
	//     the lease is stored and Disposition is acquired.
	//
	// A new request is evaluated against the Happening and schedule as they
	// are now: it is refused after the Happening closed, the slot was
	// removed or the series left localDate, and accepted on an occurrence
	// that still exists but moved to another time, since a reservation need
	// not lie inside the occurrence's window.
	//
	// Blocking is per resource: another holder's overlapping live
	// reservation of the same Resource on ANY happening and slot stored on
	// the Space's day records for localDate-2 .. localDate+2 returns
	// ErrSlotTaken, whether its occurrence or Happening is cancelled or not.
	// Day records are keyed by each happening's own local date. Two
	// overlapping reservations share an instant t, and each lies wholly on
	// its own local date, so their dates are the dates of t in their zones;
	// UTC offsets are within (-24h, +24h) (tzdata's extremes are about
	// -15:56 and +15:13, today -12:00 and +14:00), so they differ by less
	// than 48h and the dates by at most 2 days. Those five records (fewer at
	// the ends of the calendar) are read and the reservation written in one
	// transaction, so concurrent reservations of one resource serialise.
	//
	// The same holder may hold more intervals under other request IDs,
	// overlapping its own. Reservations never change occurrence timing.
	ReserveSlot(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		reservation calendariusmodels.SlotReservation,
		hold time.Duration,
	) (calendariusmodels.SlotReservationMutation, error)

	// ConfirmSlotReservation makes holder's lease made under requestID on
	// the occurrence (slotID, localDate) permanent (ExpiresAt cleared) and
	// returns it. It is idempotent:
	//   - a confirmed hold returns Disposition replayed;
	//   - a live lease is confirmed (Disposition confirmed), answered from
	//     localDate's day record alone, whatever the Happening's state now;
	//   - an expired lease still stored is evaluated as a new hold of its
	//     interval and Resource (ReserveSlot's step 2, ignoring itself) and
	//     confirmed when that passes; when it fails the error wraps
	//     ErrSlotReservationExpired (the cause is in the message, not
	//     wrapped); I/O failures are returned as they are;
	//   - nothing stored under the pair (released, never reserved, or
	//     expired and already removed by the provider) wraps
	//     ErrSlotReservationExpired.
	// So confirming after expiry is best effort: it can succeed only while
	// the expired lease is still stored, i.e. no other reservation write to
	// that day record has happened since it expired
	// (calendariusmodels.SlotReservation). Confirm before ExpiresAt.
	//
	// Known limit: a stale duplicate reserve that arrives after the pair was
	// released takes a lease (ReserveSlot step 2); if a stale duplicate
	// confirm of the same pair then arrives too, the hold becomes permanent.
	// Consumers use a fresh request ID per attempt and never confirm a pair
	// after releasing it.
	ConfirmSlotReservation(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		holder coretypes.ItemRef,
		requestID string,
	) (calendariusmodels.SlotReservationMutation, error)

	// ReleaseSlotReservation removes holder's hold made under requestID from
	// the occurrence (slotID, localDate), lease or confirmed: Disposition
	// removed. When nothing is stored under the pair it changes nothing:
	// Disposition absent. Nothing is remembered: a later ReserveSlot of the
	// pair is a new request (see ReserveSlot step 2). Repeating a release is
	// safe.
	//
	// It works on a closed or deleted Happening, on a cancelled occurrence,
	// on a deleted contact and on a slot or date that is no longer an
	// occurrence: a holder can always let go. Deleting a Happening does not
	// remove its reservations; they keep blocking their resources until
	// released (or, for leases, until they expire).
	ReleaseSlotReservation(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		holder coretypes.ItemRef,
		requestID string,
	) (calendariusmodels.SlotReleaseMutation, error)

	// ListSlotReservations lists the Space's live reservations (confirmed
	// holds and unexpired leases, by the provider's clock) that match query
	// (calendariusmodels.SlotReservationQuery), ordered by
	// calendariusmodels.CompareOccurrenceSlotReservations. Expired leases are
	// never listed. Like RecurringHappeningsFacade reads it is for trusted
	// hosts. It lists every live hold, including those on cancelled
	// occurrences, closed or deleted Happenings and slots that are no longer
	// occurrences, so a hold that blocks a resource can always be found.
	// Providers read the day records of the UTC dates of [From, To) widened
	// by one day each way (offsets are within one day), by key.
	ListSlotReservations(
		ctx context.Context,
		spaceID string,
		query calendariusmodels.SlotReservationQuery,
	) ([]calendariusmodels.OccurrenceSlotReservation, error)
}
