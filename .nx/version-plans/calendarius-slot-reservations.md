---
calendarius-contract: major
---

Add slot reservations on occurrences of recurring happenings as a capability
of their own. Holds are leases. Go: `facade4calendarius.SlotReservationsFacade` with
`ReserveSlot(…, reservation, hold)` (a lease of `hold`, 1 minute..24 hours,
`ValidateSlotReservationHold`; returns `calendariusmodels.SlotReservationMutation`
with Disposition `acquired` or `replayed` and the stored hold, whose
`ExpiresAt` the provider sets from its own clock), `ConfirmSlotReservation`
(makes a lease permanent: `confirmed`, or `replayed` when already confirmed;
`ErrSlotReservationExpired` when it cannot), `ReleaseSlotReservation`
(returns `SlotReleaseMutation` with Disposition `removed` or `absent`) and
`ListSlotReservations` (`SlotReservationQuery`, results
`OccurrenceSlotReservation`), and the sentinels `ErrSlotTaken`,
`ErrOccurrenceCancelled`, `ErrDayReservationCapacity` and
`ErrSlotReservationExpired`. `RecurringScheduleFacade` and `Occurrence` are
unchanged, so existing implementations keep compiling.

`calendariusmodels.SlotReservation` holds a Contactus contact (`Resource`)
for a `Holder` that is a linkage reference (module, collection, itemID; each
1..64 bytes of UTF-8 without whitespace, control characters, `:`, `@` or `/`,
so hyphenated IDs such as `chess-raiders` fit; each consumer defines how its
own records map onto one) over a whole-minute interval on one local day (the
occurrence's original local date: an occurrence rescheduled to another date
and the part of an overnight slot after midnight cannot be reserved; lifting
either is a contract change), with `ExpiresAt` (zero once confirmed),
`Confirmed`, `LiveAt`, `Validate`, `ValidateLocalDay`, `Overlaps`,
`Conflicts`, `SameHold`, `SlotReservationConflict` and
`CompareSlotReservations`.

Leases: from `ExpiresAt` on (now >= ExpiresAt) an unconfirmed hold blocks
nothing, counts toward no capacity and is not listed, whether or not it is
still stored. Providers remove expired leases lazily, only in their
reservation writes to the same day record; nothing depends on a cleanup task.
Nothing is remembered after a hold ends: a reserve of a released or expired
(holder, requestID) is a new request and takes a new lease, so a late
duplicate holds only until its lease lapses. Confirming a live lease always
succeeds; confirming an expired one re-checks it as a new hold and is best
effort (it fails once the expired lease was removed). Known limit: a stale
duplicate reserve followed by a stale duplicate confirm of a released pair
makes a permanent hold, so consumers use a fresh request ID per attempt and
never confirm after releasing.

A live reservation blocks its contact for other holders across every
happening and slot on the day records for localDate-2..+2; a cancelled
occurrence and a deleted contact take no new holds; a Space takes no new hold
on a local date once it holds `SlotReservationsPerDayMax` (200) live holds
there, or once the provider's storage for that date reaches a size budget the
provider defines, while releases and confirmations of live leases always
succeed. Holds live on the date's day record, which every member's calendar
reads. Replay of a live hold comes from the occurrence's stored day record
alone, answered before the Happening or any other record is read, so a retry
still answers after the Happening is cancelled or deleted or the series moves
to another weekday or zone; only new holds need an open Happening and a
current occurrence. The conformance suite `RunSlotReservationsFacadeConformance`
covers them and requires the `ConformanceReservationContactIDs` contacts and
the deleted `ConformanceDeletedContactID` contact to be seeded, a second Space
`ConformanceSecondSpaceID` with the same member and active contacts
(reservations never block or list across Spaces), and the
`DeleteHappeningRecord` and `AdvanceClock` test hooks; the recurring-schedule
suite needs no contacts.

Index entries on a day record (Firestore's single-field rules: 2 per scalar,
2 per map plus its subfields, 2 per array plus 1 per element; at most 40,000
per document). Reservations record nothing in the occurrence's request IDs.
Worst case for holds: 200 live holds, each on its own happening's
occurrence, is about 2,000 entries (each hold: 1 `happeningIDs` element, 3
maps and a one-element `reservations` array); even if the maps inside the
array were indexed field by field it would be about 7,600. The ordinary
calendar data on the same record is not bounded per day: an occurrence with a
cancellation and 20 applied request IDs is about 41 entries, more with a time
change, and nothing limits how many occurrences one Space adjusts on one
date; that is unchanged from before reservations.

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
