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
	// or, for leases, until they expire, but a lease on it can no longer be
	// confirmed (ErrSlotReservationVoided).
	ErrOccurrenceCancelled = errors.New("occurrence is cancelled")
	// ErrDayReservationCapacity is returned for a new hold when the Space
	// already holds calendariusmodels.SlotReservationsPerDayMax live
	// reservations on the occurrence's local date, or the provider's storage
	// for that date has reached a budget the provider defines (e.g. document
	// size or index entries; see calendariusmodels
	// .SlotReservationsPerDayMax for what it bounds). Releases and
	// confirmations of live leases are never refused for capacity; a
	// confirm of an expired lease is checked as a new hold, and a full day
	// refuses it as ErrSlotReservationExpired.
	ErrDayReservationCapacity = errors.New("calendar day reservation capacity reached")
	// ErrSlotReservationExpired is returned by ConfirmSlotReservation when
	// the quoted lease cannot be made permanent because it is gone or
	// lapsed: nothing is stored under (holder, requestID) with the quoted
	// leaseID any more (released, replaced by another acquisition, or
	// expired and already removed), or it expired and the re-check as a new
	// hold refused it (the provider then removes it). It is final for that
	// acquisition, i.e. for the exact key the consumer quoted (Space,
	// Happening, slot, original local date, holder, requestID and leaseID):
	// the consumer gives up the booking (e.g. cancels the card
	// authorisation), and no later confirm under that key succeeds. A
	// confirm quoting a wrong part of the key (e.g. an occurrence rebuilt
	// from a schedule changed since) also answers it, while the acquisition
	// itself is untouched, so consumers quote the key they persisted, never
	// a reconstruction. Only that committed refusal wraps it (and
	// ErrSlotReservationVoided): no method of SlotReservationsFacade returns
	// either for a failure to authorize, read or write, so a consumer that
	// sees either may act on it as final.
	ErrSlotReservationExpired = errors.New("slot reservation expired")
	// ErrSlotReservationVoided is returned by ConfirmSlotReservation when
	// a LIVE lease can no longer be honoured: its occurrence was cancelled,
	// its Happening closed or deleted, its slot removed or the series left
	// its date, or its contact was deleted (the cause is in the message, not
	// wrapped). The provider removes the lease. It is final for that
	// acquisition like ErrSlotReservationExpired: the consumer cancels the authorisation
	// instead of capturing.
	ErrSlotReservationVoided = errors.New("slot reservation voided")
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
	// own current time plus hold, inside the write
	// (calendariusmodels.SlotReservationExpiresAt), generates a LeaseID
	// (unique and unguessable, e.g. 128 random bits), and ignores
	// reservation.ExpiresAt and reservation.LeaseID. Unless
	// ConfirmSlotReservation makes it permanent first, the lease expires at
	// ExpiresAt and from then on blocks nothing
	// (calendariusmodels.SlotReservation.LiveAt).
	//
	// Checkout guidance: the lease must outlast the payment step, including
	// the provider's notification latency. With Stripe Checkout (whose
	// sessions last at least 30 minutes) take e.g. a 45-minute hold and set
	// the session's expires_at from the returned ExpiresAt minus a margin
	// (e.g. 10 minutes), so a completed payment's confirm arrives while the
	// lease lives. Confirm when the payment is authorised and capture only
	// after the confirm succeeded: a confirmed hold never lapses on its own.
	//
	// Consumer obligations (see Outcomes below; CommittedMe records its own
	// in sneat-co/commitius spec/features/committedme-accountability/
	// one-off-goal-session.md, section "Open design defects", items B2 and
	// B3):
	//   - Bind each order durably to its acquisition key (Space, Happening,
	//     slot, original local date, holder, requestID, LeaseID) before
	//     acting on the lease, and quote exactly that key in every later
	//     command; never rebuild it from the current schedule.
	//   - Decide abandonment against authorisation once, durably and
	//     mutually exclusively (e.g. one conditional transition on the
	//     order), BEFORE any release is issued. Seeing no authorisation yet
	//     is not a decision: an authorisation can still arrive (Paymentus
	//     tells "not authorised yet" apart from a terminal outcome), and a
	//     release issued on that observation can land after the
	//     authorisation confirmed the lease, removing a hold that is about
	//     to be captured (the LeaseID still matches). Once abandonment wins,
	//     a later authorisation is voided and never captured, and only then
	//     may the lease be released (or left to lapse). Once authorisation
	//     wins, the checkout-abandonment timer never releases it; a booking
	//     given up later (e.g. captured but unfulfillable) takes the
	//     compensation path below: it is released only once the
	//     authorisation is voided or a full refund has completed.
	//   - Never release a CONFIRMED acquisition while its capture or
	//     settlement is uncertain. A capture request that timed out may
	//     still have been, or still be, executed (Paymentus records its
	//     capture decision before calling the payment provider), so a
	//     timeout is not "not captured", and a lock or a single worker
	//     does not make it so: the first worker can exit, its lock with it,
	//     before the capture lands. Release a confirmed acquisition that is
	//     abandoned (e.g. captured but unfulfillable) only on definitive
	//     payment evidence: the authorisation voided, or a COMPLETED FULL
	//     refund (a partial refund leaves the buyer paying for a slot they
	//     do not get); never on a timeout or an abandonment timer alone. A
	//     legitimate reschedule of a settled booking is not an abandonment:
	//     the consumer reserves and confirms the new interval, then releases
	//     the old acquisition without refunding the order.
	//   - Recover after a process failure from the durable binding and
	//     resume the decision that won, in both directions: an order whose
	//     confirm may have committed (e.g. the process crashed after
	//     confirming, before recording its payment decision) is found by
	//     recovery, which retries the confirm under the same key and then
	//     captures or voids, and releases only once the payment is
	//     definitively voided or fully refunded; an order whose
	//     authorisation won while the lease was unconfirmed is confirmed
	//     (or, on a refusal, voided or fully refunded).
	//   - Reconcile every uncertain outcome by retrying the same command
	//     with the same key until it answers definitively.
	//
	// Outcomes: a failure to authorize, read or write storage (any error
	// other than the documented sentinels) is ambiguous: the write may have
	// committed while its acknowledgement was lost (e.g. a commit RPC that
	// timed out). Every command is safe to retry with the same arguments,
	// and the retry tells what happened: a reserve that committed returns
	// replayed with the same LeaseID while the lease lives (so a consumer
	// that never received the LeaseID gets it this way; after the lease
	// expired a retry is a new request and acquires under a new LeaseID,
	// and the lost one lapses unconfirmed); a confirm that
	// committed returns replayed with the original LeaseID; a confirm
	// refusal that committed returns ErrSlotReservationExpired (even if the
	// lost answer was ErrSlotReservationVoided), since the lease is gone; a
	// release that committed returns absent. Never assume a failed command
	// changed nothing.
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
	//     hold, lease or confirmed, unchanged, with its LeaseID (a replay
	//     does not extend a lease); with another interval or Resource it is
	//     ErrRequestIDConflict. This depends only on localDate's day record:
	//     a provider answers it before it reads the Happening, any other day
	//     record or the contact, so neither the Happening's state nor an
	//     unreadable Happening or neighbouring record stops it.
	//  2. Otherwise the request is new, even when the pair was held before
	//     and has been released or has expired: nothing is remembered after
	//     a hold ends, so a late duplicate of a reserve takes a new lease
	//     under a new LeaseID, which no command quoting the old LeaseID can
	//     confirm or release, so it lapses unless something acts on the new
	//     LeaseID (it is returned and member-readable). The Happening must
	//     exist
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
	//     the lease is stored and Disposition is acquired, and in the same
	//     transaction the provider removes every EXPIRED lease on the day
	//     records it read that would conflict with it (another holder, same
	//     Resource, overlapping), besides the expired leases of localDate's
	//     record, and no other lease on those other records. So no two
	//     conflicting holds are ever stored at once, live
	//     or expired, and a confirm of a stored lease never double-books,
	//     even across day records and under clock skew between servers: a
	//     confirm still in flight on the removed lease's record conflicts
	//     with this write, re-reads and finds the lease gone.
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

	// ConfirmSlotReservation makes the lease that ReserveSlot acquired
	// under leaseID, for holder and requestID on the occurrence (slotID,
	// localDate), permanent (ExpiresAt cleared) and returns it. It is
	// idempotent. In order:
	//   - nothing stored under the pair, or a hold acquired under another
	//     LeaseID (e.g. a late duplicate reserve's), wraps
	//     ErrSlotReservationExpired, and nothing changes;
	//   - a confirmed hold returns Disposition replayed, from localDate's
	//     day record alone;
	//   - a live lease is checked for eligibility: the Happening must exist,
	//     be open and still have localDate as an occurrence of the slot, the
	//     occurrence must not be cancelled, the reservation must still lie on
	//     the date in the slot's zone and its contact must not be deleted.
	//     It is then confirmed (Disposition confirmed); otherwise the
	//     provider removes it and returns ErrSlotReservationVoided (the
	//     cause is in the message, not wrapped);
	//   - an expired lease still stored is evaluated as a new hold of its
	//     interval and Resource (ReserveSlot's step 2, ignoring itself, and
	//     removing the conflicting expired leases it passes over) and
	//     confirmed when that passes; when it fails the provider removes it
	//     and returns ErrSlotReservationExpired (the cause is in the message,
	//     not wrapped).
	// ErrSlotReservationExpired and ErrSlotReservationVoided are definitive
	// and final for that acquisition key: the removal is committed before the error is
	// returned, so no redelivered confirm of it succeeds later. Any other
	// error (authorization, reading or writing storage) is ambiguous, never
	// one of those two sentinels: the confirm may have committed while its
	// acknowledgement was lost, so the consumer retries the SAME lease
	// (holder, requestID, leaseID), which is safe because confirming is
	// idempotent: a committed confirm answers replayed with the original
	// LeaseID, a committed refusal ErrSlotReservationExpired (see Outcomes
	// on ReserveSlot). Confirming after expiry is best effort: it can
	// succeed only while the expired lease is still stored
	// (calendariusmodels.SlotReservation). Confirm before ExpiresAt.
	//
	// A confirmed hold stays when its occurrence is later cancelled or its
	// Happening closed: the consumer handles that booking (e.g. refunds) and
	// releases the hold.
	ConfirmSlotReservation(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		holder coretypes.ItemRef,
		requestID, leaseID string,
	) (calendariusmodels.SlotReservationMutation, error)

	// ReleaseSlotReservation removes the hold that ReserveSlot acquired
	// under leaseID, for holder and requestID on the occurrence (slotID,
	// localDate), lease or confirmed: Disposition removed. When nothing is
	// stored under the pair with that LeaseID it changes nothing:
	// Disposition absent; a hold of another acquisition (another LeaseID)
	// stays. Nothing is remembered: a later ReserveSlot of the pair is a new
	// request (see ReserveSlot step 2). Repeating a release is safe: after a
	// failure (ambiguous, see Outcomes on ReserveSlot) the consumer retries
	// it, and a release that had committed answers absent.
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
		requestID, leaseID string,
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
