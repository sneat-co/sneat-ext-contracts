---
calendarius-contract: major
---

Add slot reservations to recurring happenings. Go: `RecurringScheduleFacade`
gains `ReserveSlot` and `ReleaseSlotReservation`, `calendariusmodels.SlotReservation`
(with a `Resource` that must be a Contactus contact, `Validate`,
`ValidateLocalDay`, `Overlaps`, `Conflicts`, `SameHold`,
`CompareSlotReservations`), `ErrSlotTaken`, and `Occurrence.Reservations`. A
reservation blocks its contact for other holders across every happening and
slot on the day records for localDate-2..+2; a released request ID stays used.
Behaviour change: `ValidateRecurringRequestID` now refuses request IDs starting
with the reserved prefix `~` (`RecurringRequestIDReservedPrefix`). No known
caller sends one: request IDs reach the recurring-schedule facade only from
CommittedMe's opIDs (`cm-…`) via sneat-go, and the Calendarius frontend
generates none. `SlotReservation.Validate` checks the whole minute in UTC, the
resource's contact ID must be ASCII `[A-Za-z0-9_]`, and `ValidateLocalDay`
refuses dates before year 0001 and always terminates, even on toolchains whose
`ZoneBounds` does not move forward (Go before 1.27.5). Only call `ReserveSlot`
once every running sneat-go uses the calendarius/backend release that ships
slot reservations; never roll sneat-go back below it while reservations exist,
because an older AdjustSlot rewrites the day record and drops them. The conformance suite covers
them and requires the `ConformanceReservationContactIDs` contacts to be seeded.
TypeScript: `ISlotAdjustment.reservations` (`ISlotReservation`,
`ISlotReservationResource`) on calendar day records.
