---
calendarius-contract: major
---

Add slot reservations on occurrences of recurring happenings as a capability
of their own. Go: `facade4calendarius.SlotReservationsFacade` with
`ReserveSlot` (returns `calendariusmodels.SlotReservationMutation` with
Disposition `acquired`, `replayed` or `released`), `ReleaseSlotReservation`
(returns `SlotReleaseMutation` with Disposition `removed`, `fenced` or
`absent`: a release of a pair not held yet still records it, so a reserve
still in flight holds nothing) and `ListSlotReservations` (`SlotReservationQuery`, results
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
no new holds; a Space takes no new hold on a local date once it holds
`SlotReservationsPerDayMax` (200) there, or once the provider's storage for
that date reaches a size budget the provider defines, while releases always
succeed. Holds live on the date's day record, which every member's calendar
reads. Release finality is bounded: a released (holder,
requestID) is recognised as released for at least the last 20
(`RecurringRequestIDHistoryMin`) releases (fences included) on that occurrence, so consumers
must not retry a reserve after releasing it. Replay and released answers
come from the occurrence's stored day record alone, answered before the
Happening or any other record is read,
so a retry still answers after the Happening is cancelled or deleted or the
series moves to another weekday or zone; only new holds need an open
Happening and a current occurrence. The conformance suite `RunSlotReservationsFacadeConformance`
covers them and requires the `ConformanceReservationContactIDs` contacts and
the deleted `ConformanceDeletedContactID` contact to be seeded, and a second
Space `ConformanceSecondSpaceID` with the same member and active contacts
(reservations never block or list across Spaces); the recurring-schedule
suite needs no contacts.

Behaviour changes for existing callers:
`ValidateRecurringRequestID` refuses request IDs that are not valid UTF-8,
contain control characters or surrounding whitespace, or start with the
reserved prefix `~` (`RecurringRequestIDReservedPrefix`);
`ValidateRecurringHappeningID` also refuses invalid UTF-8, control
characters, IDs over 1500 bytes and Firestore's reserved IDs (`.`, `..`,
`__…__`); no known caller sends one
(request IDs reach the recurring-schedule facade only from CommittedMe's
`cm-…` opIDs via sneat-go, and the Calendarius frontend generates none).
`AppendRequestID` keeps the last 20 request IDs and, apart from them, the last
20 `~` provider records, so reservation releases never evict an earlier
cancel's or reschedule's request ID. The recurring-schedule conformance suite
now requires a malformed space ID (`ValidateRecurringSpaceID`) to wrap
`ErrInvalidRecurringRequest` and a blank user ID to be
`ErrEventHappeningUnauthorized`, never a panic. `SetExtensionData` now
documents its validation: a malformed space or happening ID, a blank
extension ID or data that is not a JSON object
(`ValidateRecurringExtensionData`; arrays and scalars did not read back as
written) wraps `ErrInvalidRecurringRequest` before anything is read or
authorized, and the suite checks it.

Only call `ReserveSlot` once every running sneat-go uses the
calendarius/backend release that ships slot reservations; never roll sneat-go
back below it while reservations exist, because an older AdjustSlot rewrites
the day record and drops them. Reservations are stored on calendar day
records that every member of the Space can read. TypeScript:
`ISlotAdjustment.reservations` (`ISlotReservation`, `ISlotReservationResource`,
`ISlotReservationHolder`) and `ISlotAdjustment.requestIDs` on calendar day
records.
