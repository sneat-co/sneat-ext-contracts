---
calendarius-contract: major
---

Add slot reservations on occurrences of recurring happenings as a capability
of their own. Holds are leases. Go: `facade4calendarius.SlotReservationsFacade` with
`ReserveSlot(…, reservation, hold)` (a lease of `hold`, 1 minute..24 hours,
`ValidateSlotReservationHold`; returns `calendariusmodels.SlotReservationMutation`
with Disposition `acquired` or `replayed` and the stored hold, whose
`ExpiresAt` the provider sets from its own clock, in UTC truncated to
`SlotReservationTimePrecision` (microseconds), and whose `LeaseID` the
provider generates on acquisition), `ConfirmSlotReservation(…, holder,
requestID, leaseID)` (makes a lease permanent: `confirmed`, or `replayed`
when already confirmed; `ErrSlotReservationExpired` when it cannot, final
and committed; `ErrSlotReservationVoided` when the live lease's occurrence
was cancelled or its Happening closed or deleted, also final and committed,
so the consumer cancels its payment authorisation instead of capturing;
only that committed refusal wraps either sentinel, never a failure to
authorize, read or write),
`ReleaseSlotReservation(…, holder, requestID, leaseID)` (returns
`SlotReleaseMutation` with Disposition `removed` or `absent`; another
lease's hold is absent and stays) and `ListSlotReservations`
(`SlotReservationQuery`, results `OccurrenceSlotReservation`), and the
sentinels `ErrSlotTaken`, `ErrOccurrenceCancelled`,
`ErrDayReservationCapacity`, `ErrSlotReservationExpired` and
`ErrSlotReservationVoided`. Each consumer sizes the hold to cover its
checkout plus webhook latency (e.g. 45 minutes with a Stripe Checkout whose
`expires_at` is the returned ExpiresAt minus 10 minutes). Any other error is
ambiguous: the write may have committed while its acknowledgement was lost,
so the consumer retries the same command with the same acquisition key,
which is safe (a committed confirm answers `replayed` with the original
LeaseID, a committed reserve too while its lease lives (after expiry a
retry acquires under a new LeaseID), a committed confirm refusal
`ErrSlotReservationExpired`, a committed release `absent`). Refusals are
final for the exact key quoted (Space, Happening, slot, original local
date, holder, requestID, LeaseID). Consumers bind each order durably to
that key and quote it unchanged; decide abandonment against authorisation
once, durably and mutually exclusively, before any release (once
abandonment wins a later authorisation is voided and never captured; once
authorisation wins the checkout-abandonment timer never releases it, and a
booking given up later is released only once the authorisation is voided or
a full refund has completed); never release a confirmed
acquisition while capture or settlement is uncertain (a timed-out capture
may still land), and release an abandoned one only on definitive payment
evidence (authorisation voided or a completed full refund; a reschedule of
a settled booking releases the old acquisition without a refund); recover
after process failure by resuming the winning decision in both directions;
and reconcile uncertain outcomes by retrying. CommittedMe's obligations
are in commitius `one-off-goal-session.md`, section "Open design
defects", items B2 and B3. `RecurringScheduleFacade` and `Occurrence` are
unchanged, so existing implementations keep compiling.

`calendariusmodels.SlotReservation` holds a Contactus contact (`Resource`)
for a `Holder` that is a linkage reference (module, collection, itemID; each
1..64 bytes of UTF-8 without whitespace, control characters, `:`, `@` or `/`,
so hyphenated IDs such as `chess-raiders` fit; each consumer defines how its
own records map onto one) over a whole-minute interval on one local day (the
occurrence's original local date: an occurrence rescheduled to another date
and the part of an overnight slot after midnight cannot be reserved; lifting
either is a contract change), with `ExpiresAt` (zero once confirmed) and `LeaseID`
(`ValidateSlotReservationLeaseID`: 1..64 ASCII letters, digits, `_`, `-`),
`SlotReservationExpiresAt`, `Confirmed`, `LiveAt`, `Validate`, `ValidateLocalDay`, `Overlaps`,
`Conflicts`, `SameHold`, `SlotReservationConflict` and
`CompareSlotReservations`.

Leases: from `ExpiresAt` on (now >= ExpiresAt) an unconfirmed hold blocks
nothing, counts toward no capacity and is not listed, whether or not it is
still stored. Providers remove expired leases lazily, in their reservation
writes to the occurrence's own day record and optionally in any other write
to it; a new hold also removes every expired lease that would conflict with
it on the other day records it reads, and only those there, so no two
conflicting holds are ever stored at
once and two servers whose clocks disagree cannot both confirm one interval.
Nothing depends on a cleanup task. Nothing is remembered after a hold ends:
a reserve of a released or expired (holder, requestID) is a new request and
takes a new lease under a new LeaseID, which a confirm or release quoting the
old LeaseID cannot touch, so a late duplicate holds only until its lease
lapses. Confirming a live lease succeeds unless its occurrence or Happening
was cancelled, closed or deleted or its contact deleted (Voided); confirming an expired one
re-checks it as a new hold and is best effort (it fails once the expired
lease was removed). A refused confirm removes the lease.

A live reservation blocks its contact for other holders across every
happening and slot on the day records for localDate-2..+2; a cancelled
occurrence and a deleted contact take no new holds; a Space takes no new hold
on a local date once it holds `SlotReservationsPerDayMax` (200) live holds
there, or once the provider's storage for that date reaches budgets the
provider defines (Calendarius: 512 KiB of JSON and 30,000 index entries by
an upper-bound count), while releases and confirmations of live leases are
never refused for capacity and never grow the record (a confirm of an
expired lease is checked as a new hold, capacity included). The budgets bound what holds add;
ordinary calendar data on the same record is not bounded by the contract
and can fill it by itself, so ordinary writes get headroom, not a
guarantee. Holds live on the date's day record, which every member's calendar
reads. Replay of a live hold comes from the occurrence's stored day record
alone, answered before the Happening or any other record is read, so a retry
still answers after the Happening is cancelled or deleted or the series moves
to another weekday or zone; new holds, and confirmations of live leases
(else Voided), need an open Happening and a current occurrence. The conformance suite `RunSlotReservationsFacadeConformance`
covers them and requires the `ConformanceReservationContactIDs` contacts and
the deleted `ConformanceDeletedContactID` contact to be seeded, a second Space
`ConformanceSecondSpaceID` with the same member and active contacts
(reservations never block or list across Spaces), and the
`DeleteHappeningRecord`, `SetContactDeleted` (deletes or restores a seeded
contact), `AdvanceClock` and `SecondClock` (a second view of the same
storage with its own clock) test hooks; the recurring-schedule suite needs
no contacts. It checks that a refused confirm physically removes the lease
(a release under its LeaseID then finds nothing, and restoring the contact
does not bring it back), that a lease ID is never issued twice and binds
holder, request and occurrence too, and that a new hold keeps unrelated
expired leases on other day records, and that releasing an expired lease
removes it (a delayed confirm is refused).

Index entries on a day record (Firestore's single-field rules: 2 per scalar,
2 per map plus its subfields, 2 per array plus 1 per element; at most 40,000
per document). Reservations are budgeted; ordinary calendar data is not,
and bounding it is tracked separately in
https://github.com/sneat-co/calendarius/issues/228. Reservations record
nothing in the occurrence's request IDs. Calendarius counts a record's
entries with an upper bound (the fields of maps inside arrays counted as if
indexed) and refuses new holds from 30,000: a hold adds at most 41 by that
count, 200 holds at the limits 7,404, and the headroom after the last hold
is about 160 occurrence adjustments with a cancellation, a time change and
20 request IDs (61 each; an illustrative figure: richer adjustments, e.g.
a reschedule that keeps the duration and weekdays, take more, so fewer
fit). The ordinary
calendar data on the same record is not bounded per day (nothing limits
how many occurrences one Space adjusts on one date), so ordinary writes can
still approach 40,000, and Firestore's 8 MiB of index data per document, by
themselves; that is unchanged from before reservations and is tracked in
calendarius#228, not addressed here.

Behaviour changes for existing callers:
`ValidateRecurringRequestID` refuses request IDs that are not valid UTF-8 or
contain control characters or surrounding whitespace;
`ValidateRecurringHappeningID` also refuses invalid UTF-8, control
characters, IDs over 1500 bytes and Firestore's reserved IDs (`.`, `..`,
`__…__`); no known caller sends one (request IDs reach the
recurring-schedule facade only from CommittedMe's `cm-…` opIDs via sneat-go,
and the Calendarius frontend generates none). The recurring-schedule
conformance suite now requires a malformed space ID
(`ValidateRecurringSpaceID`) to wrap `ErrInvalidRecurringRequest` and a blank
user ID to be `ErrEventHappeningUnauthorized`, never a panic.
`SetExtensionData` now documents its validation: a malformed space or
happening ID, a blank extension ID or data that is not a JSON object
(`ValidateRecurringExtensionData`; arrays and scalars did not read back as
written) wraps `ErrInvalidRecurringRequest` before anything is read or
authorized, and the suite checks it; numbers read back as IEEE-754 doubles,
so integers beyond ±2^53 should be stored as strings.

Only call `ReserveSlot` once every running sneat-go uses the
calendarius/backend release that ships slot reservations; never roll sneat-go
back below it while reservations exist, because an older AdjustSlot rewrites
the day record and drops them. Reservations are stored on calendar day
records that every member of the Space can read. TypeScript:
`ISlotAdjustment.reservations` (`ISlotReservation` with optional
`expiresAt`, `ISlotReservationResource`, `ISlotReservationHolder`) and
`ISlotAdjustment.requestIDs` on calendar day records; `ICancellation.at` is a
Firestore timestamp or an ISO string.
