---
calendarius-contract: major
---

Add slot reservations to recurring happenings. Go: `RecurringScheduleFacade`
gains `ReserveSlot` and `ReleaseSlotReservation`, `calendariusmodels.SlotReservation`
(with `Validate`, `ValidateLocalDay`, `Overlaps`, `CompareSlotReservations`),
`ErrSlotTaken`, and `Occurrence.Reservations`; the conformance suite covers them.
TypeScript: `ISlotAdjustment.reservations` (`ISlotReservation`) on calendar day
records. Version plan `major` gives one 0.x bump, 0.29.0 -> 0.30.0; providers of
`RecurringScheduleFacade` must implement the two new methods.
