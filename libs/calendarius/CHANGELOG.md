## 0.32.0 (2026-12-30)

### ⚠️  Breaking Changes

- Expose incoming recurring moves on the destination calendar day with their ([abe3f33](https://github.com/sneat-co/sneat-ext-contracts/commit/abe3f33))
  original identity, effective local times, time zone and cancellation state.
  Go providers accept moves at any distance and expand each moved occurrence at
  its exact effective start. The former reschedule limit constant remains
  available for source compatibility.

### ❤️ Thank You

- Alexander Trakhimenok

## 0.31.1 (2026-12-25)

### 🩹 Fixes

- Validation names the first invalid field in declared order instead of a random ([1590b95](https://github.com/sneat-co/sneat-ext-contracts/commit/1590b95))
  one, and the conformance suites report a provider that returns no occurrences
  instead of panicking. No API change.

## 0.31.0 (2026-12-17)

### ⚠️  Breaking Changes

- Participants on Event Happenings and expected versions on recurring mutations (Go only; the npm package is unchanged and no stored field is added). ([c005002](https://github.com/sneat-co/sneat-ext-contracts/commit/c005002))

  `CreateEventHappeningRequest.Participants` and `UpdateEventHappeningRequest.Participants` (nil leaves them unchanged, an empty list clears them) are projected as `EventHappening.ParticipantIDs`, which is `firestore:"-"` so that request receipts never store it; a replayed mutation returns it nil ("not stated"). Request fingerprints change only when participants are set, so stored receipts still replay. Every applied `UpdateEventHappening` now increments `Event.Version`, also when the disposition is `unchanged`; a replay does not.

  `RecurringHappening.Version` is exposed read-only, and every applied `CancelOccurrence`, `RescheduleOccurrence` and `SetParticipants` increments it once. `RecurringScheduleFacade` gains `RescheduleOccurrenceWithOptions` and `SetParticipantsWithOptions`, whose `RecurringMutationOptions.ExpectedVersion` refuses a stale mutation with `ErrEventHappeningVersionConflict` after the request ID replay check. Callers compile unchanged; providers must implement the two methods and pass the extended conformance suites.

### ❤️ Thank You

- Alexander Trakhimenok

## 0.30.0 (2026-12-16)

### ⚠️  Breaking Changes

- Add slot reservations on occurrences of recurring happenings as a capability ([6aed683](https://github.com/sneat-co/sneat-ext-contracts/commit/6aed683))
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

### ❤️ Thank You

- Alexander Trakhimenok

## 0.29.0 (2026-11-30)

### ⚠️  Breaking Changes

- Add the live-show participant role `speaker` (may be in the call right now) to ([a65d72e](https://github.com/sneat-co/sneat-ext-contracts/commit/a65d72e))
  `HappeningParticipantRole` and `happeningParticipantRoles`, after `caller`
  (existing values, order and default unchanged), matching the calendarius
  backend. The path is spectator -> `caller` -> `speaker` -> removed = revoked;
  `participant` keeps its meaning.

  Breaking for TypeScript for the same reason as `calendarius-show-roles.md`
  (an exhaustive `switch` over the union must add a case). If that plan has not
  been released yet, both plans are consumed together and give one bump,
  0.28.0 -> 0.29.0; if it has, this plan gives 0.29.0 -> 0.30.0.

- Add the live-show participant roles `host`, `moderator` and `caller` to ([356fa6b](https://github.com/sneat-co/sneat-ext-contracts/commit/356fa6b))
  `HappeningParticipantRole` and `happeningParticipantRoles`, after the existing
  four (order and `defaultHappeningParticipantRole` unchanged), matching the
  calendarius backend.

  On the wire this is additive. For TypeScript it is breaking: widening the union
  breaks an exhaustive `switch` over it, such as the calendarius UI's
  `happeningParticipantRoleTitle`, which must add the three cases when it adopts
  this version. `major` on the 0.x train gives 0.29.0, outside the `^0.28.0`
  ranges consumers declare, so nobody receives the wider union on a routine
  patch update.

- Add the live-show participant roles `viewer` (a view-only person in a video ([85ebe13](https://github.com/sneat-co/sneat-ext-contracts/commit/85ebe13))
  show's call; a Space member or a contact, like `caller` and `speaker`) and
  `follow-upper` (a staff assignment for a private follow-up room on the show,
  already written by the calendarius backend) to `HappeningParticipantRole` and
  `happeningParticipantRoles`, after `speaker` (existing values and default
  unchanged), so the list matches the backend's
  `HappeningParticipantWellKnownRoles` exactly, in order.
  `isKnownHappeningParticipantRole` now accepts both.

  Breaking for TypeScript for the same reason as `calendarius-show-roles.md`
  (an exhaustive `switch` over the union must add a case). If the pending
  `calendarius-show-roles.md` and `calendarius-speaker-role.md` plans have not
  been released yet, all three are consumed together and give one bump; if they
  have, this plan gives the next one.

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.28.0 (2026-11-08)

### ⚠️  Breaking Changes

- Go: add `facade4calendarius.RecurringScheduleFacade`: idempotent `CreateRecurringHappening` with weekly weekday slots and an IANA zone, plus `CancelOccurrence`, `RescheduleOccurrence`, `SetParticipants` and `CancelHappening`. Each request ID is recorded per occurrence, so a late retry is a no-op. ([b98f309](https://github.com/sneat-co/sneat-ext-contracts/commit/b98f309))

  Occurrences get a stable identity (`HappeningID`, `SlotID`, `LocalDate`) and `OriginalStart`/`Cancelled`/`Rescheduled`. `RecurringHappening` gets `SpaceID` and `Participants`. Also new: `ResolveLocalTime`, `ValidateOccurrenceStart` and the `RunRecurringScheduleFacadeConformance` suite.

  No existing interface signature changes, but the documented `RecurringHappeningsFacade.ExpandOccurrences` behaviour changes:
  - cancelled occurrences are returned flagged `Cancelled`;
  - rescheduled occurrences are returned at their moved time;
  - each slot's stored zone wins over the caller's `timezone`, which is now only a fallback for legacy slots;
  - an invalid zone is an error instead of UTC.

  Consumers that key occurrences by start date (togethered) must move to `LocalDate` and skip `Cancelled`.

### ❤️ Thank You

- Alexander Trakhimenok

## 0.27.8 (2026-09-07)

### 🚀 Features

- Add server-authored financial agreement, enrollment, and linked-task-source ([5d015f7](https://github.com/sneat-co/sneat-ext-contracts/commit/5d015f7))
  contracts across Calendarius, Listus, Debtus, and Splitus: selected agreement
  charges and coverage, linked date-task navigation/reader seams, source-managed
  todo and due-task contracts, owned transfer lifecycle and repayment, and
  resolved/captured source attribution — all backward-compatible additions.

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5.1

## 0.27.7 (2026-09-06)

### 🩹 Fixes

- Publish Budgetus source completeness and recurring occurrence provenance together with the Calendarius ID-keyed day and adjusted-slot related-link contract. ([ea90e9c](https://github.com/sneat-co/sneat-ext-contracts/commit/ea90e9c))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.27.6 (2026-09-05)

### 🩹 Fixes

- Allow scheduled responsibilities to atomically carry generic extension data ([ee539d3](https://github.com/sneat-co/sneat-ext-contracts/commit/ee539d3))
  and validated same-Space related references on their Calendarius happening.

### ❤️ Thank You

- Alexander Trakhimenok

## 0.27.5 (2026-09-05)

### 🩹 Fixes

- Add generic scheduled responsibility contracts for recurring Calendarius ([c0fe406](https://github.com/sneat-co/sneat-ext-contracts/commit/c0fe406))
  happenings, ordered or fixed assignment, stable occurrence references, and
  transactional completion history. The API is additive and enables verticals to
  present chores or duties without adding another recurrence engine.

### ❤️ Thank You

- Alexander Trakhimenok

## 0.27.4 (2026-09-02)

### 🩹 Fixes

- participant role and happening tags on the calendarius contract ([31ec8fe](https://github.com/sneat-co/sneat-ext-contracts/commit/31ec8fe))

  PATCH, not minor, and the distinction is load-bearing rather than modest. Every
  change here is purely ADDITIVE — new exports plus one narrowing of a type with
  zero references — so no consumer has to change to keep working. Under 0.x caret
  semantics `^0.27.0` means `>=0.27.0 <0.28.0`, so cutting 0.28.0 would fall
  OUTSIDE the range three published manifests already declare
  (`@sneat/extension-contactus-ui@0.14.0`, and calendarius' own `-ui` and
  `-runtime` peers), forcing an upstream republish of contactus-ui and a
  consumer-bump wave for a release that breaks nobody. 0.27.4 satisfies all three
  as they stand.

  Adds `IHappeningBase.tags`, the closed `HappeningParticipantRole` vocabulary
  with its list/default/guard, `IHappeningContactRef` (the typed
  add/remove-participant ref carrying the optional role), and the tag limits plus
  the normaliser that mirrors what the server stores. `IHappeningParticipant` was
  adopted rather than deleted: its untyped `roles?: string[]` becomes
  `readonly HappeningParticipantRole[]`, which narrows a type nothing referenced.

  Also widens `happeningTagError`'s control-character class to the C1 range
  (U+0080–U+009F) so it matches Go's `unicode.IsControl` exactly, closing a gap
  where a tag passed the client guard and was then refused by the server.

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5.1

## 0.27.3 (2026-08-26)

### 🩹 Fixes

- feat(calendarius-contract): migrate calendarius contract (npm + Go) from sneat-co/sneat-libs and sneat-co/ext-calendarius ([1e1cd5e](https://github.com/sneat-co/sneat-ext-contracts/commit/1e1cd5e))

  Migrate @sneat/extension-calendarius-contract into sneat-ext-contracts monorepo, API-identical to npm's published 0.27.2 (fresh build byte-diffed against the npm tarball: .d.ts and .mjs both identical; 0.27.1 and 0.27.2 are themselves content-identical on npm). Provenance: sneat-co/sneat-libs, libs/extensions/calendarius/contract @ 344831c (sole current publisher; not modified by this branch — removing calendarius from its release set is owed separately). Go backend (github.com/sneat-co/sneat-ext-contracts/calendarius) migrated from sneat-co/ext-calendarius backend/ @ tag backend/v0.0.6 (the weekly/fortnightly/monthly/yearly recurrence-validation fix), GOWORK=off build/vet/test green.

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5