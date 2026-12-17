---
calendarius-contract: major
eventius-contract: patch
---

Participants on Event Happenings and expected versions on recurring mutations (Go only; the npm package is unchanged and no stored field is added).

`CreateEventHappeningRequest.Participants` and `UpdateEventHappeningRequest.Participants` (nil leaves them unchanged, an empty list clears them) are projected as `EventHappening.ParticipantIDs`, which is `firestore:"-"` so that request receipts never store it; a replayed mutation returns it nil ("not stated"). Request fingerprints change only when participants are set, so stored receipts still replay. Every applied `UpdateEventHappening` now increments `Event.Version`, also when the disposition is `unchanged`; a replay does not.

`RecurringHappening.Version` is exposed read-only, and every applied `CancelOccurrence`, `RescheduleOccurrence` and `SetParticipants` increments it once. `RecurringScheduleFacade` gains `RescheduleOccurrenceWithOptions` and `SetParticipantsWithOptions`, whose `RecurringMutationOptions.ExpectedVersion` refuses a stale mutation with `ErrEventHappeningVersionConflict` after the request ID replay check. Callers compile unchanged; providers must implement the two methods and pass the extended conformance suites.
