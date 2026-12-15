package facade4calendarius

import (
	"context"
	"errors"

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
	// provider keeps). Holds made before the cancellation stay until released.
	ErrOccurrenceCancelled = errors.New("occurrence is cancelled")
	// ErrDayReservationCapacity is returned for a new hold when the
	// occurrence's calendar day record already stores
	// calendariusmodels.SlotReservationsPerDayMax reservations or its Go JSON
	// encoding is at least calendariusmodels.SlotReservationDayBytesMax
	// bytes.
	// Releases are never refused for capacity.
	ErrDayReservationCapacity = errors.New("calendar day reservation capacity reached")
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
	// ReserveSlot holds reservation.Resource from reservation.StartsAt for
	// reservation.Minutes for reservation.Holder. The reservation is stored
	// on one occurrence, identified by its ORIGINAL local date in the slot's
	// zone, and must lie on that local date
	// (calendariusmodels.SlotReservation.ValidateLocalDay). A slot without a
	// stored time zone is refused with ErrInvalidRecurringRequest. The
	// reservation need not lie inside the occurrence's own window.
	//
	// Checks run in this order, all in one transaction, after the arguments
	// are validated and userID is authorized:
	//  1. The Happening exists (ErrRecurringHappeningNotFound) and is not
	//     closed (ErrRecurringHappeningClosed).
	//  2. Replay: (Holder, RequestID) already held on the occurrence's stored
	//     day record with the same interval and Resource
	//     (SlotReservation.SameHold) returns Disposition replayed; with another
	//     interval or Resource it is ErrRequestIDConflict.
	//  3. Released: (Holder, RequestID) was released from the occurrence
	//     and is among its last calendariusmodels.RecurringRequestIDHistoryMin
	//     (20) releases (release records never evict request IDs) returns
	//     Disposition released and holds nothing. The caller must not treat
	//     the interval as held. Finality is bounded: after more releases on
	//     the occurrence the pair may be acquired again, so consumers must
	//     not retry a reserve after releasing it.
	//  4. New holds only, against the CURRENT schedule: the slot must exist
	//     (ErrRecurringHappeningNotFound), localDate must be an occurrence of
	//     its recurrence rule (ErrOccurrenceNotFound) and
	//     the reservation must lie on it in the slot's current zone
	//     (ErrInvalidRecurringRequest); a cancelled occurrence returns
	//     ErrOccurrenceCancelled; a Resource that is not a contact of the
	//     Space, or whose contact record has status "deleted"
	//     (briefs4contactus.ContactStatusDeleted), returns
	//     ErrInvalidRecurringRequest (the provider reads the contact through
	//     the Contactus contract's record envelope; whether the contact may be
	//     booked, e.g. is a mentor, is the caller's decision); a full day
	//     record returns ErrDayReservationCapacity; another holder's
	//     overlapping reservation of the same Resource returns ErrSlotTaken.
	//     Otherwise the hold is stored and Disposition is acquired.
	//
	// Steps 2 and 3 read only localDate's stored day record (a provider
	// reads it before any other day record or the contact), so a retry after
	// the series changed (another weekday, time or zone, or the slot was
	// removed) still answers replayed or released for a hold made before the
	// change, and an unreadable neighbouring record does not stop it, while
	// a new hold on a date that is no longer an occurrence is refused.
	//
	// Blocking is per resource: another holder's overlapping reservation of
	// the same Resource on ANY happening and slot stored on the Space's day
	// records for localDate-2 .. localDate+2 returns ErrSlotTaken, whether its
	// occurrence or Happening is cancelled or not. Day records are keyed by
	// each happening's own local date. Two overlapping reservations share an
	// instant t, and each lies wholly on its own local date, so their dates
	// are the dates of t in their zones; UTC offsets are within (-24h, +24h)
	// (tzdata's extremes are about -15:56 and +15:13, today -12:00 and
	// +14:00), so they differ by less than 48h and the dates by at most 2
	// days. Those five records (fewer at the ends of the calendar) are read
	// and the reservation written in one transaction, so concurrent
	// reservations of one resource serialise.
	//
	// The same holder may hold more intervals under other request IDs,
	// overlapping its own. Reservations never change occurrence timing.
	ReserveSlot(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		reservation calendariusmodels.SlotReservation,
	) (calendariusmodels.SlotReservationMutation, error)

	// ReleaseSlotReservation removes holder's reservation made under
	// requestID from the occurrence (slotID, localDate) and remembers the pair
	// (see ReserveSlot). Releasing a reservation that does not exist is a
	// no-op. It reads the day record directly, so it works on a closed or
	// deleted Happening, on a cancelled occurrence, on a deleted contact and
	// on a slot or date that is no longer an occurrence: a holder can always
	// let go. Deleting a Happening does not remove its reservations; they
	// keep blocking their resources until released.
	ReleaseSlotReservation(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		holder coretypes.ItemRef,
		requestID string,
	) error

	// ListSlotReservations lists the Space's reservations that match query
	// (calendariusmodels.SlotReservationQuery), ordered by
	// calendariusmodels.CompareOccurrenceSlotReservations. Like
	// RecurringHappeningsFacade reads it is for trusted hosts. It lists every
	// stored hold, including those on cancelled occurrences, closed or
	// deleted Happenings and slots that are no longer occurrences, so a hold
	// that blocks a resource can always be found. Providers read the day
	// records of the UTC dates of [From, To) widened by one day each way
	// (offsets are within one day), by key.
	ListSlotReservations(
		ctx context.Context,
		spaceID string,
		query calendariusmodels.SlotReservationQuery,
	) ([]calendariusmodels.OccurrenceSlotReservation, error)
}
