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
`ValidateRecurringRequestID` now refuses request IDs starting with the reserved
prefix `~` (`RecurringRequestIDReservedPrefix`). The conformance suite covers
them and requires the `ConformanceReservationContactIDs` contacts to be seeded.
TypeScript: `ISlotAdjustment.reservations` (`ISlotReservation`,
`ISlotReservationResource`) on calendar day records.
