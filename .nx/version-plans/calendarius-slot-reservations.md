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
(module, collection, itemID; 1..64 ASCII letters, digits or underscores each)
over a whole-minute interval on one local day, with `Validate`,
`ValidateLocalDay`, `Overlaps`, `Conflicts`, `SameHold`,
`SlotReservationConflict` and `CompareSlotReservations`. A reservation blocks
its contact for other holders across every happening and slot on the day
records for localDate-2..+2; a cancelled occurrence and a deleted contact take
no new holds; a day stores at most `SlotReservationsPerDayMax` (200)
reservations; a released request ID stays used. The conformance suite
`RunSlotReservationsFacadeConformance` covers them and requires the
`ConformanceReservationContactIDs` contacts and the deleted
`ConformanceDeletedContactID` contact to be seeded; the recurring-schedule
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
`ErrEventHappeningUnauthorized`, never a panic.

Only call `ReserveSlot` once every running sneat-go uses the
calendarius/backend release that ships slot reservations; never roll sneat-go
back below it while reservations exist, because an older AdjustSlot rewrites
the day record and drops them. Reservations are stored on calendar day
records that every member of the Space can read. TypeScript:
`ISlotAdjustment.reservations` (`ISlotReservation`, `ISlotReservationResource`,
`ISlotReservationHolder`) on calendar day records.
