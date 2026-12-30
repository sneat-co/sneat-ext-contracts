package facade4calendariustest

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
)

// every stands for all the calls of a method.
const every = -1

// corruption is one way a provider can be wrong: the nth call of method
// returns a result changed as changes (";"-separated paths, see corrupted)
// say. want is the start of the failure the suite must report for it.
type corruption struct {
	method  string
	nth     int
	changes string
	want    string
}

func (c corruption) apply(made call, result any, err error) (any, error) {
	if made.method == c.method && (c.nth == every || made.nth == c.nth) {
		for change := range strings.SplitSeq(c.changes, ";") {
			result = corrupted(result, change)
		}
	}
	return result, err
}

var corruptions = []struct {
	suite, check string
	corruptions  []corruption
}{
	{"events", "TitleOnlyEventIsCanonicalAndUnscheduled", []corruption{
		{"Create", 0, "Disposition", `CreateEventHappening() disposition = "createdx", want created`},
		{"Create", 0, "Event", "CreateEventHappening() returned an empty canonical ID"},
		{"Create", 0, "Event.CreatedBy", `CreateEventHappening() CreatedBy = "user1x", want "user1"`},
		{"Create", 0, "Event.CreatedAt.zero", "CreateEventHappening() returned no creation timestamp"},
		{"Create", 0, "Event.Type", `CreateEventHappening() returned invalid mutation: unknown happening type "singlex"`},
		{"Get", 0, "ID", "GetEventHappening() = "},
		{"Create", 0, "Event.Date=2026-08-01;Event.Time=12:30;Event.TimeZone=Europe/Dublin;Event.UTCOffset=+01:00;Event.DurationMinutes", "title-only event is scheduled:"},
	}},
	{"events", "CreateProjectsInitialHappeningOwnedPrices", []corruption{
		{"Create", 0, "Event.WithHappeningPrices.Prices", "created prices = "},
	}},
	{"events", "CreateAttachesImmutableParentThroughDerivedHierarchy", []corruption{
		{"Create", 1, "Event.Hierarchy.ParentHappeningID", "child hierarchy = "},
		{"Get", 0, "Version", "parent after child attach = "},
		{"Get", 0, "WithHappeningPrices.Prices", "node-local prices lost: parent=[] child="},
	}},
	{"events", "PartialPlanningDoesNotClaimScheduled", []corruption{
		{"Create", 0, "Event.Date", "partial planning fields were not preserved:"},
		{"Create", 0, "Event.Date=2026-08-01;Event.Time=12:30;Event.TimeZone=Europe/Dublin;Event.UTCOffset=+01:00;Event.DurationMinutes", "date-and-location-only event is scheduled:"},
	}},
	{"events", "UpdateConvergesOnScheduleWithoutChangingIdentity", []corruption{
		{"Update", 0, "Disposition", `UpdateEventHappening() disposition = "changedx", want changed`},
		{"Update", 0, "Event.ID", `UpdateEventHappening() changed identity from "1" to "1x"`},
		{"Update", 0, "Event.Time=", "date-and-time event is not scheduled:"},
	}},
	{"events", "RecurringRootUpdateValidatesCompleteResultAtomically", []corruption{
		{"Update", 0, "Disposition", "renamed recurring root = "},
		{"Get", 0, "ID", "rejected recurring schedule patch changed projection:"},
	}},
	{"events", "ListIncludesPlannedAndScheduledEvents", []corruption{
		{"List", 0, "dropped", "ListEventHappenings() returned 1 events, want 2:"},
		{"List", 0, "reversed", "ListEventHappenings() order = "},
	}},
	{"events", "CreateRetryIsReusedAndConflictingReuseFails", []corruption{
		{"Create", 1, "Disposition", "retry = "},
	}},
	{"events", "UpdatePatchIsIdempotentAndPreservesOmittedFields", []corruption{
		{"Update", 0, "Event.Date", "patch lost omitted fields:"},
		{"Update", 1, "Disposition", `retry disposition = "reusedx", want reused`},
	}},
	{"events", "UpdateWithAllOptionalFieldsAndUnchangedDisposition", []corruption{
		{"Update", 0, "Disposition", `disposition = "changedx", want changed`},
		{"Update", 1, "Disposition", `same update disposition = "unchangedx", want unchanged`},
		{"Update", 1, "Event.Version", "same update version = "},
	}},
	{"events", "ConcurrentCreateReplaysOneCanonicalEvent", []corruption{
		{"Create", 0, "Event.ID", `concurrent create returned IDs "1" and "1x"`},
		{"Create", 0, "Disposition", `concurrent create disposition = "createdx", want created or reused`},
		{"Create", every, "Disposition=created", "concurrent create count = 12, want 1"},
	}},
	{"events", "ParticipantsAreReplacedKeptAndCleared", []corruption{
		{"Create", 0, "Disposition", "create = "},
		{"Update", 0, "Disposition", "add = "},
		{"Update", 3, "Event.Title", `nil with a title keeps them: title = "Renamedx", want "Renamed"`},
	}},
	{"provider", "CanonicalRowReceiptReplayAndAuditAreAtomic", []corruption{
		{"Create", 0, "Disposition", `invalid mutation projection: unknown disposition "createdx"`},
		{"Create", 0, "Event.ID", "canonical stored row = "},
		{"Create", 2, "Disposition", "replay = "},
		{"Update", 0, "Disposition", "receipt = "},
		{"Observe", 0, "Receipts", "receipt matches for "},
	}},
	{"provider", "ParticipantsAreStoredOnlyOnTheCanonicalRow", []corruption{
		{"Observe", 0, "Happenings.0.Version", "stored row = "},
		{"Observe", 0, "Receipts", "receipts = "},
	}},
	{"provider", "RecurringUpdateRejectsInvalidCompleteResultWithoutProviderMutation", []corruption{
		{"Update", 0, "Event.Type", "renamed recurring projection lost canonical recurrence:"},
		{"Observe", 0, "Happenings.0.CanonicalRecurrence", "raw canonical recurrence = "},
		{"Get", 0, "ID", "rejected recurring schedule patch changed projection:"},
	}},
	{"provider", "HierarchyIsDerivedFromReciprocalLinkageAndEachNodeOwnsPrices", []corruption{
		{"Get", 0, "Type", "recurring root projection = "},
		{"Get", 0, "WithHappeningPrices.Prices", "node 0 canonical price = "},
		{"Observe", 0, "Happenings.0.CanonicalRecurrence", "root canonical recurrence storage = "},
		{"Observe", 0, "Happenings.1.CanonicalRecurrence", `single node "2" has canonical recurrence storage:`},
		{"Observe", 0, "Receipts", "hierarchy atomic state = "},
		{"Get", 0, "Hierarchy.ParentHappeningID", `event "1" hierarchy = `},
		{"Observe", 0, "Happenings.0.SpaceID", "raw Linkage is not reciprocal:"},
		{"Observe", 0, "Happenings.0.Linkage", "raw Linkage is not reciprocal:"},
		{"Observe", 0, "Happenings.0.RelatedIDs", "raw Linkage is not reciprocal:"},
	}},
	{"provider", "ConcurrentCreateCommitsOneRowReceiptAndAudit", []corruption{
		{"Create", 0, "Event.ID", `concurrent IDs = "1" and "1x"`},
		{"Create", 0, "Disposition", `concurrent disposition = "createdx"`},
		{"Create", every, "Disposition=created", "created results = 12, want 1"},
	}},
	{"provider", "ConcurrentChildCreateCommitsOneReciprocalLinkageEdge", []corruption{
		{"Create", 1, "Event.ID", "concurrent child result = "},
		{"Create", 1, "Disposition", `concurrent child disposition = "createdx"`},
		{"Get", 0, "Version", "parent after concurrent child = "},
		{"Create", every, "Disposition=created", "created child results = 12, want 1"},
	}},
	{"provider", "ConcurrentUpdateCommitsOneVersionReceiptAndAudit", []corruption{
		{"Update", 0, "Event.ID", "concurrent update result = "},
		{"Update", 0, "Disposition", `concurrent disposition = "changedx"`},
		{"Observe", 0, "Receipts.0.AuditCount", "receipt audit count = "},
		{"Update", every, "Disposition=changed", "changed results = 12, want 1"},
	}},
	{"provider", "IdempotencyScopeSeparatesPrincipalAndSpaceButRejectsCrossOperation", []corruption{
		{"Create", 0, "Disposition", "independent scopes were not independently created:"},
	}},
	{"provider", "FiniteAccessAndReceiptScopesAreValidatedBeforeDALAccess", []corruption{
		{"Observe", 0, "Receipts", "invalid scopes changed provider state:"},
	}},
	{"provider", "InvalidInputLeavesNoRowsReceiptsOrAudit", []corruption{
		{"Observe", 0, "Receipts", "failed commands persisted state:"},
	}},
	{"provider", "GetAndListFilterCanonicalActiveEventsAndOrderDeterministically", []corruption{
		{"List", 0, "dropped", "list = "},
		{"List", 0, "reversed", `list[0].ID = "planned-b", want "seed-2"`},
	}},
	{"provider", "ProjectionReusesHappeningOwnedPriceItems", []corruption{
		{"Get", 0, "WithHappeningPrices.Prices", "projected prices = "},
	}},
	{"recurring", "CreateIsIdempotentAndConflictsOnChangedPayload", []corruption{
		{"Create", 0, "SlotIDs", "CreateRecurringHappening() = "},
	}},
	{"recurring", "ExpectedVersionRefusesStaleMutations", []corruption{
		{"Expand", 0, "", "ExpandOccurrences() returned no occurrences"},
		{"Expand", 0, "dropped", "reschedule: occurrence = "},
	}},
	{"recurring", "ExpansionKeepsWallClockAcrossDSTWithStableIdentity", []corruption{
		{"Expand", 0, "dropped", "occurrences = "},
		{"Expand", 0, "reversed", "occurrence[0] identity = "},
		{"Expand", 0, "0.End", "occurrence[0] timing = "},
	}},
	{"recurring", "CancelAndRescheduleOccurrences", []corruption{
		{"Expand", 0, "dropped", "occurrences = "},
		{"Expand", 0, "reversed", "cancelled occurrence = "},
		{"Expand", 0, "1.End", "rescheduled occurrence = "},
		{"Expand", 1, "dropped", "reinstated occurrence = "},
		{"Expand", 2, "dropped", "after moving out = "},
	}},
	{"recurring", "EveryAppliedMutationIncrementsVersionOnce", []corruption{
		{"Get", 0, "Version", "version before the first mutation = "},
		{"Get", 1, "Version", "version after cancel 1 (first) = "},
		{"Get", 21, "Version", "version after a refused mutation = "},
	}},
	{"recurring", "LateRetryNeverUndoesNewerChange", []corruption{
		{"Expand", 0, "dropped", "late retry undid the reschedule:"},
	}},
	{"recurring", "RescheduleRejectsUnstorableStarts", []corruption{
		{"Expand", 0, "dropped", "fold reschedule = "},
		{"Expand", 0, "0.End", "fold reschedule = "},
	}},
	{"recurring", "MoveIntoWindowThenCancel", []corruption{
		{"Expand", 0, "dropped", "moved-in occurrences = "},
		{"Expand", 1, "dropped", "cancel after reschedule = "},
	}},
	{"recurring", "LongMovesUseExactStartAndPreserveOriginalIdentity", []corruption{
		{"Expand", 0, "dropped", "want 1 moved occurrences"},
		{"Expand", 0, "0.LocalDate=2027-01-19", "moved occurrences = "},
		{"Expand", 1, "", "moved start at the exclusive end of the range:"},
		{"Expand", 2, "", "moved occurrence still expands at its original start:"},
		{"Expand", 3, "0.LocalDate=2026-10-22", "range spanning original and destination contains 2 copies"},
		{"Expand", 4, "dropped", "want 2 moved occurrences"},
		{"Expand", 5, "0.Cancelled", "moved occurrences = "},
		{"Expand", 6, "0.Start", "moved occurrences = "},
		{"Expand", 7, "0.LocalDate=2026-10-22", "moved occurrences = "},
		{"Expand", 8, "dropped", "want 1 moved occurrences"},
		{"Expand", 9, "", "return to the original day emitted the old time:"},
		{"Expand", 10, "", "return to the original day left a previous destination:"},
		{"Expand", 11, "0.LocalDate=2026-10-22", "moved occurrences = "},
	}},
	{"recurring", "MalformedSpaceIDOrBlankUserIsAnErrorNotAPanic", []corruption{
		{"Expand", 0, "0.Cancelled", "refused writes changed the occurrence:"},
	}},
	{"slots", "ReserveSlotDispositionsAndOverlaps", []corruption{
		{"Reserve", 0, "Reservation.Holder", "ReserveSlot(a/a1) returned "},
		{"Reserve", 0, "Reservation.LeaseID", "ReserveSlot(a/a1) replay returned"},
		{"Reserve", 0, "Reservation.ExpiresAt.zero", "a new hold is a lease:"},
		{"Reserve", 0, "Reservation.ExpiresAt", "replay moved ExpiresAt"},
		{"ListSlots", 0, "dropped", "listed = "},
		{"ListSlots", 0, "0.SlotID", "first listed = "},
		{"Reserve", 0, "Reservation.LeaseID=no-such-lease", `ReserveSlot(a/a1) acquired again under lease "no-such-lease"`},
	}},
	{"slots", "RetryAfterTheHappeningClosedStillAnswers", []corruption{
		{"ListSlots", 0, "dropped", "listed after closing = "},
	}},
	{"slots", "ReservationsBlockTheResourceAcrossHappeningsSlotsAndDays", []corruption{
		{"ListSlots", 0, "dropped", "listed by resource = "},
		{"ListSlots", 1, "dropped", "listed by happening = "},
	}},
	{"slots", "SpacesAreIsolated", []corruption{
		{"ListSlots", 0, "dropped", "listed in space1 = "},
	}},
	{"slots", "ReservationsBlockTheResourceTwoDayRecordsApart", []corruption{
		{"ListSlots", 0, "dropped", "listed = "},
	}},
	{"slots", "ReleaseSlotReservationIsIdempotent", []corruption{
		{"ListSlots", 0, "dropped", "after foreign releases = "},
		{"ListSlots", 1, "", "after release = "},
	}},
	{"slots", "LeasesExpireAndStopBlocking", []corruption{
		{"ListSlots", 0, "dropped", "listed before expiry = "},
		{"ListSlots", 1, "", "listed at expiry = "},
		{"Reserve", 4, "Reservation.ExpiresAt", "a new lease must end later:"},
	}},
	{"slots", "ConfirmMakesTheHoldPermanent", []corruption{
		{"Reserve", 1, "Reservation.ExpiresAt", "replay of a confirmed hold = "},
		{"ListSlots", 0, "dropped", "listed long after confirming = "},
		{"ListSlots", 1, "dropped", "listed after voiding = "},
	}},
	{"slots", "ConfirmAfterExpiry/free", []corruption{
		{"ListSlots", 0, "dropped", "listed after a late confirm = "},
	}},
	{"slots", "ConfirmAfterExpiry/taken", []corruption{
		{"ListSlots", 0, "", "listed after a refused confirm = "},
	}},
	{"slots", "ConfirmVoidsALeaseWhoseContactWasDeleted", []corruption{
		{"ListSlots", 0, "", "listed after voiding = "},
	}},
	{"slots", "LeaseDurationsAndProviderFields", []corruption{
		{"Reserve", 0, "Reservation.ExpiresAt", "a 24h and a 1m lease end 22h59m0s apart"},
		{"Reserve", 2, "Reservation.ExpiresAt", "a 47m and a 1m lease end 1h46m0s apart"},
		{"Reserve", 3, "Reservation.ExpiresAt", "a replay moved ExpiresAt"},
		{"ListSlots", 0, "dropped", "listed = "},
		{"Reserve", 1, "Reservation.LeaseID", "listed b1 = "},
		{"Reserve", every, "Reservation.LeaseID=same", `conformance: lease ID "same" was issued before`},
	}},
	{"slots", "LeaseIDsBindConfirmAndRelease", []corruption{
		{"ListSlots", 0, "dropped", "after another lease's confirm and release = "},
		{"ListSlots", 1, "dropped", "after the stale confirm and release = "},
		{"ListSlots", 2, "", "after the release = "},
		{"ListSlots", 3, "dropped", "after stale and mismatched commands = "},
	}},
	{"slots", "ExpiredLeasesNeverDoubleBook", []corruption{
		{"ListSlots", 0, "dropped", "0 confirmed holds of one interval, want 1"},
	}},
	{"slots", "LateDuplicatesOnlyLease", []corruption{
		{"ListSlots", 0, "dropped", "listed after the duplicate lapsed = "},
		{"ListSlots", 1, "dropped", "listed on the full day = "},
	}},
	{"slots", "CancelledOccurrenceRefusesNewHoldsOnly", []corruption{
		{"ListSlots", 0, "dropped", "listed on a cancelled occurrence = "},
		{"ListSlots", 1, "dropped", "listed on a closed happening = "},
		{"ListSlots", 2, "", "after releases on a closed happening = "},
	}},
	{"slots", "HolderAndRequestIDDoNotCollide", []corruption{
		{"ListSlots", 0, "dropped", "listed = "},
	}},
	{"slots", "DayReservationCapacity", []corruption{
		{"ListSlots", 0, "dropped", "listed after the leases lapsed = "},
	}},
	{"slots", "ListSlotReservationsRange", []corruption{
		{"ListSlots", every, "", "overlapping start: listed = []"},
	}},
	{"slots", "SlotReservationErrors", []corruption{
		{"Reserve", 0, "Disposition", "result = {Disposition:x"},
		{"Release", 0, "Disposition", "result = {Disposition:x"},
		{"ListSlots", 0, "", "refused calls stored = "},
	}},
}

// TestSuitesReportEveryWrongResult proves that each rule of the suites has
// teeth: a provider that breaks only that rule fails with its message.
func TestSuitesReportEveryWrongResult(t *testing.T) {
	t.Parallel()
	for _, check := range corruptions {
		t.Run(check.suite+"/"+check.check, func(t *testing.T) {
			t.Parallel()
			for _, c := range check.corruptions {
				failures, _ := runBroken(t, check.suite, check.check, c.apply)
				assertReported(t, fmt.Sprintf("%s %d with %q changed", c.method, c.nth, c.changes), failures, c.want)
			}
		})
	}
}

func assertReported(t *testing.T, broken string, failures []string, want string) {
	t.Helper()
	for _, failure := range failures {
		if strings.Contains(failure, want) {
			return
		}
	}
	t.Errorf("%s: reported %q, want %q", broken, failures, want)
}

func TestProviderSuiteReportsAReplayOfTheLaterProjection(t *testing.T) {
	t.Parallel()
	// The update answers with the event as created, so the replay of the
	// create cannot be told from it.
	var created calendariusmodels.EventHappeningMutation
	failures, _ := runBroken(t, "provider", "CanonicalRowReceiptReplayAndAuditAreAtomic", func(c call, result any, err error) (any, error) {
		mutation, _ := result.(calendariusmodels.EventHappeningMutation)
		switch {
		case c.method == "Create" && c.nth == 0:
			created = mutation
		case c.method == "Update" && c.nth == 0:
			mutation.Event = created.WithoutParticipants().Event
			return mutation, err
		}
		return result, err
	})
	assertReported(t, "the update", failures, "replay leaked the later mutable projection instead of the durable original result")
}

func TestSlotSuiteReportsAWrappedConfirmCause(t *testing.T) {
	t.Parallel()
	failures, _ := runBroken(t, "slots", "ConfirmAfterExpiry/closed", func(c call, result any, err error) (any, error) {
		if c.method == "Confirm" && err != nil {
			err = fmt.Errorf("%w: %w", err, facade4calendarius.ErrRecurringHappeningClosed)
		}
		return result, err
	})
	assertReported(t, "confirm", failures, "the cause recurring happening is closed must not be wrapped")
}

func TestRecurringSuiteReportsAPanic(t *testing.T) {
	t.Parallel()
	failures, _ := runBroken(t, "recurring", "SetExtensionDataValidationIsAnErrorNotAPanic", func(c call, result any, err error) (any, error) {
		if c.method == "SetExtensionData" {
			panic("nil document")
		}
		return result, err
	})
	assertReported(t, "SetExtensionData", failures, "invalid JSON: panicked: nil document")
}

func TestReceiptAssertionRejectsAnInvalidScope(t *testing.T) {
	t.Parallel()
	rec := newRecordingT("receipt")
	rec.Run("receipt", func(t conformanceT) {
		assertOneReceipt(t, EventHappeningsProviderObservation{Receipts: []EventHappeningReceiptObservation{{}}},
			calendariusmodels.EventHappeningRequestScope{}, "", "", "", calendariusmodels.EventHappeningMutation{})
	})
	assertReported(t, "an empty scope", *rec.failures, "persisted receipt has invalid durable scope: ")
}

func TestParticipantsMustBeExcludedFromFirestore(t *testing.T) {
	t.Parallel()
	type storesParticipants struct {
		ParticipantIDs []string `firestore:"participantIDs"`
	}
	type noParticipants struct{}
	for _, event := range []reflect.Type{reflect.TypeFor[storesParticipants](), reflect.TypeFor[noParticipants]()} {
		rec := newRecordingT("tag")
		rec.Run("tag", func(t conformanceT) { assertParticipantsAreNotStored(t, event) })
		assertReported(t, event.Name(), *rec.failures, event.Name()+".ParticipantIDs tag = ")
	}
}
