---
calendarius-contract: major
---

Add slot reservations on occurrences of recurring happenings as a capability
of their own. Go: `facade4calendarius.SlotReservationsFacade` with
`ReserveSlot` (returns `calendariusmodels.SlotReservationMutation` with
Disposition `acquired`, `replayed` or `released`), `ReleaseSlotReservation`
and `ListSlotReservations` (`SlotReservationQuery`, results
`OccurrenceSlotReservation`), and the sentinels `ErrSlotTaken`,
`ErrOccurrenceCancelled` and `ErrDayReservationCapacity`.
`RecurringScheduleFacade` and `Occurrence` are unchanged, so existing
implementations keep compiling. `calendariusmodels.SlotReservation` holds a
Contactus contact (`Resource`) for a `Holder` that is a linkage reference
(module, collection, itemID; each 1..64 bytes of UTF-8 without whitespace,
control characters, `:`, `@` or `/`, so hyphenated IDs such as
`chess-raiders` fit; each consumer defines how its own records map onto one)
over a whole-minute interval on one local day (the occurrence's original
local date: an occurrence rescheduled to another date and the part of an
overnight slot after midnight cannot be reserved; lifting either is a
contract change), with `Validate`,
`ValidateLocalDay`, `Overlaps`, `Conflicts`, `SameHold`,
`SlotReservationConflict` and `CompareSlotReservations`. A reservation blocks
its contact for other holders across every happening and slot on the day
records for localDate-2..+2; a cancelled occurrence and a deleted contact take
no new holds; a day record takes no new hold once it stores
`SlotReservationsPerDayMax` (200) reservations or its Go JSON encoding
reaches `SlotReservationDayBytesMax` (512 KiB, which bounds accumulated
release records too; every provider uses that measure), while releases
always succeed. Release finality is bounded: a released (holder,
requestID) is recognised as released for at least the last 20
(`RecurringRequestIDHistoryMin`) releases on that occurrence, so consumers
must not retry a reserve after releasing it. Replay and released answers
come from the occurrence's stored day record alone, read before any other
record and before the Happening's state or the current schedule is checked,
so a retry still answers after the Happening is cancelled or deleted or the
series moves to another weekday or zone; only new holds need an open
Happening and a current occurrence. The conformance suite `RunSlotReservationsFacadeConformance`
covers them and requires the `ConformanceReservationContactIDs` contacts and
the deleted `ConformanceDeletedContactID` contact to be seeded, and a second
Space `ConformanceSecondSpaceID` with the same member and active contacts
(reservations never block or list across Spaces); the recurring-schedule
suite needs no contacts.

Behaviour changes for existing callers:
`ValidateRecurringRequestID` refuses request IDs starting with the reserved
prefix `~` (`RecurringRequestIDReservedPrefix`); no known caller sends one
(request IDs reach the recurring-schedule facade only from CommittedMe's
`cm-…` opIDs via sneat-go, and the Calendarius frontend generates none).
`AppendRequestID` keeps the last 20 request IDs and, apart from them, the last
20 `~` provider records, so reservation releases never evict an earlier
cancel's or reschedule's request ID. The recurring-schedule conformance suite
now requires a malformed space ID (`ValidateRecurringSpaceID`) to wrap
`ErrInvalidRecurringRequest` and a blank user ID to be
`ErrEventHappeningUnauthorized`, never a panic. `SetExtensionData` now
documents its validation: a malformed space or happening ID, a blank
extension ID or invalid JSON wraps `ErrInvalidRecurringRequest` before
anything is read or authorized, and the suite checks it.

Only call `ReserveSlot` once every running sneat-go uses the
calendarius/backend release that ships slot reservations; never roll sneat-go
back below it while reservations exist, because an older AdjustSlot rewrites
the day record and drops them. Reservations are stored on calendar day
records that every member of the Space can read. TypeScript:
`ISlotAdjustment.reservations` (`ISlotReservation`, `ISlotReservationResource`,
`ISlotReservationHolder`) on calendar day records.
