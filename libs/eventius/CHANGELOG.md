## 0.0.13 (2026-12-30)

### 🩹 Fixes

- Accept Calendarius contract 0.32 as a peer while preserving the previous compatible versions. ([86ea947](https://github.com/sneat-co/sneat-ext-contracts/commit/86ea947))

### 🧱 Updated Dependencies

- Updated calendarius-contract to 0.32.0

### ❤️ Thank You

- Alexander Trakhimenok

## 0.0.12 (2026-12-25)

### 🩹 Fixes

- Follows the calendarius contract patch that it depends on. No change of its own. ([e3ba2fe](https://github.com/sneat-co/sneat-ext-contracts/commit/e3ba2fe))

### 🧱 Updated Dependencies

- Updated calendarius-contract to 0.31.1

## 0.0.11 (2026-12-17)

### 🩹 Fixes

- Participants on Event Happenings and expected versions on recurring mutations (Go only; the npm package is unchanged and no stored field is added). ([c005002](https://github.com/sneat-co/sneat-ext-contracts/commit/c005002))

  `CreateEventHappeningRequest.Participants` and `UpdateEventHappeningRequest.Participants` (nil leaves them unchanged, an empty list clears them) are projected as `EventHappening.ParticipantIDs`, which is `firestore:"-"` so that request receipts never store it; a replayed mutation returns it nil ("not stated"). Request fingerprints change only when participants are set, so stored receipts still replay. Every applied `UpdateEventHappening` now increments `Event.Version`, also when the disposition is `unchanged`; a replay does not.

  `RecurringHappening.Version` is exposed read-only, and every applied `CancelOccurrence`, `RescheduleOccurrence` and `SetParticipants` increments it once. `RecurringScheduleFacade` gains `RescheduleOccurrenceWithOptions` and `SetParticipantsWithOptions`, whose `RecurringMutationOptions.ExpectedVersion` refuses a stale mutation with `ErrEventHappeningVersionConflict` after the request ID replay check. Callers compile unchanged; providers must implement the two methods and pass the extended conformance suites.

### 🧱 Updated Dependencies

- Updated calendarius-contract to 0.31.0

### ❤️ Thank You

- Alexander Trakhimenok

## 0.0.10 (2026-12-16)

### 🩹 Fixes

- Accept `@sneat/extension-calendarius-contract` 0.30 as a peer (range ([c5b5a4c](https://github.com/sneat-co/sneat-ext-contracts/commit/c5b5a4c))
  `^0.28.0 || ^0.29.0 || ^0.30.0`). Eventius uses only the Happening types,
  which 0.30.0 leaves unchanged.

### 🧱 Updated Dependencies

- Updated calendarius-contract to 0.30.0

### ❤️ Thank You

- Alexander Trakhimenok

## 0.0.9 (2026-11-30)

### 🩹 Fixes

- Bump @sneat/extension-template-contract to 0.0.39 and @sneat/extension-calendarius-contract to ^0.28.0. ([53c6941](https://github.com/sneat-co/sneat-ext-contracts/commit/53c6941))

### 🧱 Updated Dependencies

- Updated calendarius-contract to 0.29.0

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.0.8 (2026-09-02)

### 🩹 Fixes

- publish caret peer ranges for @sneat/* (no exact peer pins) ([5bf2069](https://github.com/sneat-co/sneat-ext-contracts/commit/5bf2069))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5.1

## 0.0.7 (2026-08-31)

### 🩹 Fixes

- chore(contracts): release peers targeting Sneat Libraries 0.27.6 ([a5f58ec](https://github.com/sneat-co/sneat-ext-contracts/commit/a5f58ec))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.0.6 (2026-08-26)

### 🩹 Fixes

- Migrate eventius contract into sneat-ext-contracts (provenance: sneat-co/ext-eventius@e144e4596266304c6f027754b25243d734f253d7) ([a1d033f](https://github.com/sneat-co/sneat-ext-contracts/commit/a1d033f))

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5