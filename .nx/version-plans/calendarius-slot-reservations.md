---
calendarius-contract: major
---

Add slot reservations to recurring happenings. Go: `RecurringScheduleFacade`
gains `ReserveSlot` and `ReleaseSlotReservation`, `calendariusmodels.SlotReservation`
(with a linkage `Resource`, `Validate`, `ValidateLocalDay`, `Overlaps`,
`Conflicts`, `CompareSlotReservations`), `ErrSlotTaken`, and
`Occurrence.Reservations`. A reservation blocks its resource for other holders
across every happening and slot on the day records for localDate-1..+1; a
released request ID stays used. The conformance suite covers them.
TypeScript: `ISlotAdjustment.reservations` (`ISlotReservation`,
`ISlotReservationResource`) on calendar day records. Version plan `major` gives one 0.x bump, 0.29.0 -> 0.30.0; providers of
`RecurringScheduleFacade` must implement the two new methods.
