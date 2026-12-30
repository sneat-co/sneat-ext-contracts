package facade4calendariustest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
)

// RecurringScheduleConformanceUserID is a member of
// RecurringScheduleConformanceSpaceID; RecurringScheduleConformanceOutsiderID
// is not. A harness must seed them before returning the facade.
const (
	RecurringScheduleConformanceUserID     = "user1"
	RecurringScheduleConformanceOutsiderID = "outsider"
	RecurringScheduleConformanceSpaceID    = "space1"
)

// ConformanceRecurringRequest is the weekly Thursday 18:00 Europe/Dublin
// availability Happening every conformance subtest starts from.
func ConformanceRecurringRequest(requestID string) calendariusmodels.CreateRecurringHappeningRequest {
	return calendariusmodels.CreateRecurringHappeningRequest{
		RequestID:    requestID,
		Kind:         calendariusmodels.RecurringKindAvailability,
		Title:        "Mentor availability",
		TimeZone:     "Europe/Dublin",
		StartDate:    "2026-10-01",
		Slots:        []calendariusmodels.RecurringWeeklySlot{{Weekdays: []calendariusmodels.WeekdayCode{calendariusmodels.Thursday}, Start: "18:00", DurationMinutes: 60}},
		Participants: []string{"mentor1"},
		Extensions:   map[string]json.RawMessage{"commitius": json.RawMessage(`{"purpose":"availability"}`)},
	}
}

// RunRecurringScheduleFacadeConformance verifies the portable behaviour of a
// RecurringScheduleFacade. newFacade must return a fresh implementation for
// each subtest, with the conformance user/space/outsider fixtures seeded.
func RunRecurringScheduleFacadeConformance(
	t *testing.T,
	newFacade func(t *testing.T) facade4calendarius.RecurringScheduleFacade,
) {
	t.Helper()
	runOn(t, newFacade, runRecurringScheduleFacadeConformance)
}

func runRecurringScheduleFacadeConformance(
	t conformanceT,
	newFacade func(t conformanceT) facade4calendarius.RecurringScheduleFacade,
) {
	t.Helper()
	ctx := context.Background()
	const user, space = RecurringScheduleConformanceUserID, RecurringScheduleConformanceSpaceID
	dublin, _ := time.LoadLocation("Europe/Dublin")
	// Thursdays 2026-10-22 (IST, UTC+1) and 2026-10-29 (GMT, UTC+0) straddle
	// the 2026-10-25 Dublin DST end.
	from := time.Date(2026, time.October, 20, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, time.November, 3, 0, 0, 0, 0, time.UTC)

	create := func(t conformanceT, facade facade4calendarius.RecurringScheduleFacade, requestID string) string {
		t.Helper()
		created, err := facade.CreateRecurringHappening(ctx, user, space, ConformanceRecurringRequest(requestID))
		if err != nil {
			t.Fatalf("CreateRecurringHappening() error = %v", err)
		}
		if created.HappeningID == "" || created.Disposition != calendariusmodels.RecurringHappeningCreated ||
			!slices.Equal(created.SlotIDs, []string{"0"}) {
			t.Fatalf("CreateRecurringHappening() = %+v", created)
		}
		return created.HappeningID
	}
	expand := func(t conformanceT, facade facade4calendarius.RecurringScheduleFacade, happeningID string) []calendariusmodels.Occurrence {
		t.Helper()
		occurrences, err := facade.ExpandOccurrences(ctx, space, happeningID, "", from, to)
		if err != nil {
			t.Fatalf("ExpandOccurrences() error = %v", err)
		}
		return occurrences
	}
	firstOccurrence := func(t conformanceT, facade facade4calendarius.RecurringScheduleFacade, happeningID string) calendariusmodels.Occurrence {
		t.Helper()
		occurrences := expand(t, facade, happeningID)
		if len(occurrences) == 0 {
			t.Fatalf("ExpandOccurrences() returned no occurrences")
		}
		return occurrences[0]
	}

	t.Run("CreateIsIdempotentAndConflictsOnChangedPayload", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-1")
		replay, err := facade.CreateRecurringHappening(ctx, user, space, ConformanceRecurringRequest("create-1"))
		if err != nil || replay.HappeningID != id || replay.Disposition != calendariusmodels.RecurringHappeningReused {
			t.Fatalf("replay = (%+v, %v), want reused %s", replay, err, id)
		}
		changed := ConformanceRecurringRequest("create-1")
		changed.Title = "Changed"
		if _, err = facade.CreateRecurringHappening(ctx, user, space, changed); !errors.Is(err, facade4calendarius.ErrRequestIDConflict) {
			t.Fatalf("changed payload error = %v, want ErrRequestIDConflict", err)
		}
		got, err := facade.GetRecurring(ctx, space, id)
		if err != nil || !got.Active || got.SpaceID != space || !slices.Equal(got.Participants, []string{"mentor1"}) ||
			string(got.Extensions["commitius"]) != `{"purpose":"availability"}` {
			t.Fatalf("GetRecurring() = (%+v, %v)", got, err)
		}
	})

	t.Run("CreateRejectsInvalidTimeZoneAndOutsider", func(t conformanceT) {
		facade := newFacade(t)
		invalid := ConformanceRecurringRequest("create-invalid")
		invalid.TimeZone = "Mars/Olympus"
		if _, err := facade.CreateRecurringHappening(ctx, user, space, invalid); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) {
			t.Fatalf("invalid zone error = %v", err)
		}
		if _, err := facade.CreateRecurringHappening(ctx, RecurringScheduleConformanceOutsiderID, space, ConformanceRecurringRequest("create-outsider")); !errors.Is(err, facade4calendarius.ErrEventHappeningUnauthorized) {
			t.Fatalf("outsider error = %v, want ErrEventHappeningUnauthorized", err)
		}
	})

	t.Run("ExpansionKeepsWallClockAcrossDSTWithStableIdentity", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-dst")
		occurrences := expand(t, facade, id)
		if len(occurrences) != 2 {
			t.Fatalf("occurrences = %+v, want 2", occurrences)
		}
		for i, wantDate := range []string{"2026-10-22", "2026-10-29"} {
			o := occurrences[i]
			if o.HappeningID != id || o.SlotID != "0" || o.LocalDate != wantDate || o.Cancelled || o.Rescheduled {
				t.Fatalf("occurrence[%d] identity = %+v", i, o)
			}
			// The same local hour on both dates is a different UTC hour.
			if local := o.Start.In(dublin); local.Hour() != 18 || local.Format(time.DateOnly) != wantDate ||
				!o.OriginalStart.Equal(o.Start) || o.End.Sub(o.Start) != time.Hour {
				t.Fatalf("occurrence[%d] timing = %+v", i, o)
			}
		}
	})

	t.Run("CancelAndRescheduleOccurrences", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-adjust")
		for range 2 { // replay is a no-op
			if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-22", "mentor away", "cancel-1"); err != nil {
				t.Fatalf("CancelOccurrence() error = %v", err)
			}
		}
		moved := time.Date(2026, time.October, 30, 9, 30, 0, 0, dublin)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-29", moved, "move-1"); err != nil {
			t.Fatalf("RescheduleOccurrence() error = %v", err)
		}
		occurrences := expand(t, facade, id)
		if len(occurrences) != 2 {
			t.Fatalf("occurrences = %+v, want 2", occurrences)
		}
		if o := occurrences[0]; o.LocalDate != "2026-10-22" || !o.Cancelled {
			t.Fatalf("cancelled occurrence = %+v", o)
		}
		if o := occurrences[1]; o.LocalDate != "2026-10-29" || !o.Rescheduled || o.Cancelled || !o.Start.Equal(moved) ||
			o.End.Sub(o.Start) != time.Hour || o.OriginalStart.In(dublin).Hour() != 18 {
			t.Fatalf("rescheduled occurrence = %+v", o)
		}
		// Rescheduling a cancelled occurrence reinstates it.
		reinstated := time.Date(2026, time.October, 22, 19, 0, 0, 0, dublin)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-22", reinstated, "move-2"); err != nil {
			t.Fatalf("RescheduleOccurrence(cancelled) error = %v", err)
		}
		if o := firstOccurrence(t, facade, id); o.Cancelled || !o.Start.Equal(reinstated) {
			t.Fatalf("reinstated occurrence = %+v", o)
		}
		// A move out of the window drops the occurrence from it.
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-29", to.Add(24*time.Hour), "move-3"); err != nil {
			t.Fatalf("RescheduleOccurrence(out) error = %v", err)
		}
		if got := expand(t, facade, id); len(got) != 1 || got[0].LocalDate != "2026-10-22" {
			t.Fatalf("after moving out = %+v", got)
		}
	})

	t.Run("OccurrenceMutationErrors", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-errors")
		checks := []struct {
			name string
			err  error
			want error
		}{
			{"unknown slot", facade.CancelOccurrence(ctx, user, space, id, "9", "2026-10-22", "", "r1"), facade4calendarius.ErrRecurringHappeningNotFound},
			{"unknown happening", facade.CancelOccurrence(ctx, user, space, "missing", "0", "2026-10-22", "", "r2"), facade4calendarius.ErrRecurringHappeningNotFound},
			{"not an occurrence", facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-23", "", "r3"), facade4calendarius.ErrOccurrenceNotFound},
			{"before start date", facade.CancelOccurrence(ctx, user, space, id, "0", "2026-09-24", "", "r4"), facade4calendarius.ErrOccurrenceNotFound},
			{"bad date", facade.CancelOccurrence(ctx, user, space, id, "0", "22-10-2026", "", "r5"), calendariusmodels.ErrInvalidRecurringRequest},
			{"no request ID", facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-22", "", ""), calendariusmodels.ErrInvalidRecurringRequest},
			{"outsider", facade.CancelOccurrence(ctx, RecurringScheduleConformanceOutsiderID, space, id, "0", "2026-10-22", "", "r7"), facade4calendarius.ErrEventHappeningUnauthorized},
			{"duplicate participants", facade.SetParticipants(ctx, user, space, id, []string{"a", "a"}, "r8"), calendariusmodels.ErrInvalidRecurringRequest},
		}
		for _, check := range checks {
			if !errors.Is(check.err, check.want) {
				t.Errorf("%s: error = %v, want %v", check.name, check.err, check.want)
			}
		}
	})

	t.Run("SetParticipantsAndCancelHappening", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-participants")
		if err := facade.SetParticipants(ctx, user, space, id, []string{"mentor2", "member1"}, "participants-1"); err != nil {
			t.Fatalf("SetParticipants() error = %v", err)
		}
		if got, err := facade.GetRecurring(ctx, space, id); err != nil || !slices.Equal(got.Participants, []string{"mentor2", "member1"}) {
			t.Fatalf("GetRecurring() = (%+v, %v)", got, err)
		}
		for range 2 { // replay is a no-op
			if err := facade.CancelHappening(ctx, user, space, id, "group closed", "cancel-happening"); err != nil {
				t.Fatalf("CancelHappening() error = %v", err)
			}
		}
		if got, err := facade.GetRecurring(ctx, space, id); err != nil || got.Active {
			t.Fatalf("GetRecurring() after cancel = (%+v, %v)", got, err)
		}
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-22", "", "late"); !errors.Is(err, facade4calendarius.ErrRecurringHappeningClosed) {
			t.Fatalf("CancelOccurrence(closed) error = %v", err)
		}
	})

	// version reads the stored RecurringHappening.Version.
	version := func(t conformanceT, facade facade4calendarius.RecurringScheduleFacade, happeningID string) int64 {
		t.Helper()
		got, err := facade.GetRecurring(ctx, space, happeningID)
		if err != nil {
			t.Fatalf("GetRecurring() error = %v", err)
		}
		return got.Version
	}
	expecting := func(version int64) calendariusmodels.RecurringMutationOptions {
		return calendariusmodels.RecurringMutationOptions{ExpectedVersion: &version}
	}

	t.Run("EveryAppliedMutationIncrementsVersionOnce", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-version")
		want := version(t, facade, id)
		if want != 0 {
			t.Fatalf("version before the first mutation = %d, want 0", want)
		}
		moved := time.Date(2026, time.October, 30, 9, 30, 0, 0, dublin)
		none := calendariusmodels.RecurringMutationOptions{}
		for _, mutation := range []struct {
			name  string
			apply func(requestID string) error
		}{
			{"cancel", func(requestID string) error {
				return facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-22", "mentor away", requestID)
			}},
			{"reschedule", func(requestID string) error {
				return facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-29", moved, requestID)
			}},
			{"reschedule with zero options", func(requestID string) error {
				return facade.RescheduleOccurrenceWithOptions(ctx, user, space, id, "0", "2026-10-29", moved, requestID, none)
			}},
			{"participants", func(requestID string) error {
				return facade.SetParticipants(ctx, user, space, id, []string{"member1"}, requestID)
			}},
			{"participants with zero options", func(requestID string) error {
				return facade.SetParticipantsWithOptions(ctx, user, space, id, []string{"member1"}, requestID, none)
			}},
		} {
			// The second request changes nothing but still is a new mutation.
			for _, requestID := range []string{mutation.name + " 1", mutation.name + " 2"} {
				want++
				for _, attempt := range []string{"first", "replay"} {
					if err := mutation.apply(requestID); err != nil {
						t.Fatalf("%s (%s) error = %v", requestID, attempt, err)
					}
					if got := version(t, facade, id); got != want {
						t.Fatalf("version after %s (%s) = %d, want %d", requestID, attempt, got, want)
					}
				}
			}
		}
		// Refused mutations leave it alone.
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-23", "", "refused"); !errors.Is(err, facade4calendarius.ErrOccurrenceNotFound) {
			t.Fatalf("CancelOccurrence(not an occurrence) error = %v", err)
		}
		if got := version(t, facade, id); got != want {
			t.Fatalf("version after a refused mutation = %d, want %d", got, want)
		}
	})

	t.Run("ExpectedVersionRefusesStaleMutations", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-expected-version")
		base := version(t, facade, id)
		first := time.Date(2026, time.October, 22, 19, 0, 0, 0, dublin)
		stale := time.Date(2026, time.October, 22, 20, 0, 0, 0, dublin)
		reschedule := func(start time.Time, requestID string, expected int64) error {
			return facade.RescheduleOccurrenceWithOptions(ctx, user, space, id, "0", "2026-10-22", start, requestID, expecting(expected))
		}
		setParticipants := func(participant, requestID string, expected int64) error {
			return facade.SetParticipantsWithOptions(ctx, user, space, id, []string{participant}, requestID, expecting(expected))
		}
		assertState := func(step string, wantVersion int64, wantStart time.Time, wantParticipant string) {
			t.Helper()
			got, err := facade.GetRecurring(ctx, space, id)
			if err != nil || got.Version != wantVersion || !slices.Equal(got.Participants, []string{wantParticipant}) {
				t.Fatalf("%s: GetRecurring() = (%+v, %v), want version %d with %s", step, got, err, wantVersion, wantParticipant)
			}
			if o := firstOccurrence(t, facade, id); !o.Start.Equal(wantStart) {
				t.Fatalf("%s: occurrence = %+v, want start %v", step, o, wantStart)
			}
		}

		if err := reschedule(first, "move-1", base); err != nil {
			t.Fatalf("reschedule at the current version: %v", err)
		}
		assertState("reschedule", base+1, first, "mentor1")
		if err := setParticipants("a", "people-1", base+1); err != nil {
			t.Fatalf("participants at the current version: %v", err)
		}
		assertState("participants", base+2, first, "a")

		// The replay check comes first: the quoted versions are stale by now.
		if err := reschedule(first, "move-1", base); err != nil {
			t.Fatalf("reschedule replay: %v", err)
		}
		if err := setParticipants("a", "people-1", base+1); err != nil {
			t.Fatalf("participants replay: %v", err)
		}
		// Bidirectional cross-method replay shares one request-ID history.
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-22", stale, "move-1"); err != nil {
			t.Fatalf("legacy reschedule replay of options request: %v", err)
		}
		if err := facade.SetParticipants(ctx, user, space, id, []string{"b"}, "people-1"); err != nil {
			t.Fatalf("legacy participants replay of options request: %v", err)
		}
		assertState("replays", base+2, first, "a")

		// Legacy mutations replayed through WithOptions with a stale expected version stay no-ops.
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-22", stale, "legacy-move"); err != nil {
			t.Fatalf("legacy reschedule: %v", err)
		}
		if err := facade.SetParticipants(ctx, user, space, id, []string{"c"}, "legacy-people"); err != nil {
			t.Fatalf("legacy participants: %v", err)
		}
		assertState("legacy mutations", base+4, stale, "c")
		if err := reschedule(first, "legacy-move", base); err != nil {
			t.Fatalf("options replay of legacy reschedule with stale version: %v", err)
		}
		if err := setParticipants("a", "legacy-people", base); err != nil {
			t.Fatalf("options replay of legacy participants with stale version: %v", err)
		}
		assertState("cross-method replays", base+4, stale, "c")

		// Restore base+4 baseline before conflict assertions.
		cur := base + 4
		for _, expected := range []int64{base, cur - 1, cur + 1} {
			if err := reschedule(first, "move-2", expected); !errors.Is(err, facade4calendarius.ErrEventHappeningVersionConflict) {
				t.Fatalf("reschedule expecting %d: error = %v, want ErrEventHappeningVersionConflict", expected, err)
			}
			if err := setParticipants("b", "people-2", expected); !errors.Is(err, facade4calendarius.ErrEventHappeningVersionConflict) {
				t.Fatalf("participants expecting %d: error = %v, want ErrEventHappeningVersionConflict", expected, err)
			}
		}
		assertState("conflicts", cur, stale, "c")

		// A conflict did not record its request ID, so it can still be applied.
		if err := reschedule(first, "move-2", cur); err != nil {
			t.Fatalf("reschedule after a conflict: %v", err)
		}
		if err := setParticipants("b", "people-2", cur+1); err != nil {
			t.Fatalf("participants after a conflict: %v", err)
		}
		assertState("applied after conflicts", cur+2, first, "b")

		// An unchanged mutation, and one of another occurrence, are barriers too.
		if err := setParticipants("b", "people-3", cur+2); err != nil {
			t.Fatalf("unchanged participants: %v", err)
		}
		if err := reschedule(stale, "move-delayed", cur+2); !errors.Is(err, facade4calendarius.ErrEventHappeningVersionConflict) {
			t.Fatalf("reschedule delayed past an unchanged mutation: error = %v, want ErrEventHappeningVersionConflict", err)
		}
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-29", "", "cancel-other"); err != nil {
			t.Fatalf("CancelOccurrence() error = %v", err)
		}
		if err := setParticipants("c", "people-delayed", cur+3); !errors.Is(err, facade4calendarius.ErrEventHappeningVersionConflict) {
			t.Fatalf("participants delayed past a cancellation: error = %v, want ErrEventHappeningVersionConflict", err)
		}
		assertState("barriers", cur+4, first, "b")

		for _, expected := range []int64{-1, calendariusmodels.EventHappeningMaxSafeInteger + 1} {
			if err := reschedule(first, "move-malformed", expected); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) {
				t.Errorf("reschedule expecting %d: error = %v, want ErrInvalidRecurringRequest", expected, err)
			}
			if err := setParticipants("c", "people-malformed", expected); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) {
				t.Errorf("participants expecting %d: error = %v, want ErrInvalidRecurringRequest", expected, err)
			}
		}
	})

	t.Run("LateRetryNeverUndoesNewerChange", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-retry")
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-22", "", "cancel-r1"); err != nil {
			t.Fatalf("CancelOccurrence() error = %v", err)
		}
		moved := time.Date(2026, time.October, 22, 19, 0, 0, 0, dublin)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-22", moved, "move-r2"); err != nil {
			t.Fatalf("RescheduleOccurrence() error = %v", err)
		}
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-22", "", "cancel-r1"); err != nil {
			t.Fatalf("late CancelOccurrence retry error = %v", err)
		}
		if o := firstOccurrence(t, facade, id); o.Cancelled || !o.Start.Equal(moved) {
			t.Fatalf("late retry undid the reschedule: %+v", o)
		}
		for _, step := range []struct{ requestID, participant string }{{"p1", "a"}, {"p2", "b"}, {"p1", "a"}} {
			if err := facade.SetParticipants(ctx, user, space, id, []string{step.participant}, step.requestID); err != nil {
				t.Fatalf("SetParticipants(%s) error = %v", step.requestID, err)
			}
		}
		if got, err := facade.GetRecurring(ctx, space, id); err != nil || !slices.Equal(got.Participants, []string{"b"}) {
			t.Fatalf("late SetParticipants retry = (%+v, %v)", got, err)
		}
	})

	t.Run("RescheduleRejectsUnstorableStarts", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-unstorable")
		// 2026-10-25 01:30 occurs twice in Dublin: 00:30Z (IST) then 01:30Z (GMT).
		for name, start := range map[string]time.Time{
			"zero":                     {},
			"five-digit year":          time.Date(10000, time.May, 1, 9, 0, 0, 0, time.UTC),
			"end year overflows":       time.Date(9999, time.December, 31, 23, 30, 0, 0, dublin),
			"second pass through fold": time.Date(2026, time.October, 25, 1, 30, 0, 0, time.UTC),
			"seconds":                  time.Date(2026, time.October, 23, 10, 0, 30, 0, dublin),
		} {
			if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-22", start, "r-"+name); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) {
				t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
			}
		}
		first := time.Date(2026, time.October, 25, 0, 30, 0, 0, time.UTC)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-22", first, "r-first"); err != nil {
			t.Fatalf("first pass through fold error = %v", err)
		}
		if o := firstOccurrence(t, facade, id); !o.Start.Equal(first) || !o.End.Equal(first.Add(time.Hour)) {
			t.Fatalf("fold reschedule = %+v, want %v to %v", o, first, first.Add(time.Hour))
		}
	})

	t.Run("MoveIntoWindowThenCancel", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-move-in")
		moved := time.Date(2026, time.October, 21, 12, 0, 0, 0, dublin)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-15", moved, "move-in"); err != nil {
			t.Fatalf("RescheduleOccurrence() error = %v", err)
		}
		occurrences := expand(t, facade, id)
		if len(occurrences) != 3 || occurrences[0].LocalDate != "2026-10-15" || !occurrences[0].Rescheduled || !occurrences[0].Start.Equal(moved) {
			t.Fatalf("moved-in occurrences = %+v", occurrences)
		}
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-15", "", "cancel-moved"); err != nil {
			t.Fatalf("CancelOccurrence() error = %v", err)
		}
		if o := firstOccurrence(t, facade, id); o.LocalDate != "2026-10-15" || !o.Cancelled || !o.Rescheduled || !o.Start.Equal(moved) {
			t.Fatalf("cancel after reschedule = %+v", o)
		}
	})

	t.Run("LongMovesUseExactStartAndPreserveOriginalIdentity", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-long-move")
		const slotID, originalDate = "0", "2026-10-22"
		original := time.Date(2026, time.October, 22, 18, 0, 0, 0, dublin)
		otherOriginal := time.Date(2026, time.October, 29, 18, 0, 0, 0, dublin)
		otherDate := otherOriginal.Format(time.DateOnly)
		forward := time.Date(2027, time.January, 19, 0, 15, 0, 0, dublin)
		backward := time.Date(2026, time.July, 7, 0, 15, 0, 0, dublin)
		read := func(start, end time.Time) []calendariusmodels.Occurrence {
			t.Helper()
			got, err := facade.ExpandOccurrences(ctx, space, id, "", start.UTC(), end.UTC())
			if err != nil {
				t.Fatalf("ExpandOccurrences(%v, %v) error = %v", start, end, err)
			}
			return got
		}
		type expectedOccurrence struct {
			original  time.Time
			cancelled bool
		}
		checkMoved := func(start time.Time, expected ...expectedOccurrence) {
			t.Helper()
			got := read(start, start.Add(time.Minute))
			if len(got) != len(expected) {
				t.Fatalf("at %v got %+v, want %d moved occurrences", start, got, len(expected))
			}
			for _, want := range expected {
				date := want.original.Format(time.DateOnly)
				if !slices.ContainsFunc(got, func(o calendariusmodels.Occurrence) bool {
					return o.HappeningID == id && o.SlotID == slotID && o.LocalDate == date && o.OriginalStart.Equal(want.original) &&
						o.Rescheduled && o.Cancelled == want.cancelled && o.Start.Equal(start) && o.End.Equal(start.Add(time.Hour))
				}) {
					t.Fatalf("moved occurrences = %+v, want %s/%s/%s at %v (cancelled=%t)", got, id, slotID, date, start, want.cancelled)
				}
			}
		}

		if err := facade.RescheduleOccurrence(ctx, user, space, id, slotID, originalDate, forward, "move-forward"); err != nil {
			t.Fatalf("long move forward: %v", err)
		}
		checkMoved(forward, expectedOccurrence{original: original})
		if got := read(forward.Add(-time.Minute), forward); len(got) != 0 {
			t.Fatalf("moved start at the exclusive end of the range: %+v", got)
		}
		if got := read(original, original.Add(time.Minute)); len(got) != 0 {
			t.Fatalf("moved occurrence still expands at its original start: %+v", got)
		}
		count := 0
		for _, occurrence := range read(original, forward.Add(time.Minute)) {
			if occurrence.HappeningID == id && occurrence.SlotID == slotID && occurrence.LocalDate == originalDate {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("range spanning original and destination contains %d copies, want 1", count)
		}
		if err := facade.RescheduleOccurrence(ctx, user, space, id, slotID, otherDate, forward, "move-other"); err != nil {
			t.Fatalf("move second original date to the same start: %v", err)
		}
		other := expectedOccurrence{original: otherOriginal}
		checkMoved(forward, expectedOccurrence{original: original}, other)
		if err := facade.CancelOccurrence(ctx, user, space, id, slotID, originalDate, "", "cancel-long-move"); err != nil {
			t.Fatalf("cancel moved original identity: %v", err)
		}
		checkMoved(forward, expectedOccurrence{original: original, cancelled: true}, other)

		if err := facade.RescheduleOccurrence(ctx, user, space, id, slotID, originalDate, backward, "move-backward"); err != nil {
			t.Fatalf("long move backward before the series start: %v", err)
		}
		checkMoved(backward, expectedOccurrence{original: original})
		checkMoved(forward, other)

		returnStart := original.Add(time.Hour)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, slotID, originalDate, returnStart, "return-to-original-day"); err != nil {
			t.Fatalf("move back to the original day at a new time: %v", err)
		}
		checkMoved(returnStart, expectedOccurrence{original: original})
		if got := read(original, returnStart); len(got) != 0 {
			t.Fatalf("return to the original day emitted the old time: %+v", got)
		}
		if got := read(backward, backward.Add(time.Minute)); len(got) != 0 {
			t.Fatalf("return to the original day left a previous destination: %+v", got)
		}
		checkMoved(forward, other)
	})

	t.Run("MalformedSpaceIDOrBlankUserIsAnErrorNotAPanic", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-blank-user")
		moved := time.Date(2026, time.October, 22, 19, 0, 0, 0, dublin)
		for _, c := range []struct {
			userID, spaceID string
			want            error
		}{
			{user, "bad-space", calendariusmodels.ErrInvalidRecurringRequest},
			{"", space, facade4calendarius.ErrEventHappeningUnauthorized},
			{"  ", space, facade4calendarius.ErrEventHappeningUnauthorized},
		} {
			calls := map[string]func() error{
				"create": func() error {
					_, err := facade.CreateRecurringHappening(ctx, c.userID, c.spaceID, ConformanceRecurringRequest("create-bad-actor"))
					return err
				},
				"cancel occurrence": func() error {
					return facade.CancelOccurrence(ctx, c.userID, c.spaceID, id, "0", "2026-10-22", "", "r1")
				},
				"reschedule": func() error {
					return facade.RescheduleOccurrence(ctx, c.userID, c.spaceID, id, "0", "2026-10-22", moved, "r1")
				},
				"participants": func() error { return facade.SetParticipants(ctx, c.userID, c.spaceID, id, nil, "r1") },
				"cancel":       func() error { return facade.CancelHappening(ctx, c.userID, c.spaceID, id, "closed", "r1") },
			}
			for name, call := range calls {
				withoutPanic(t, fmt.Sprintf("%s by %q in %q", name, c.userID, c.spaceID), func() {
					if err := call(); !errors.Is(err, c.want) {
						t.Errorf("%s by %q in %q: error = %v, want %v", name, c.userID, c.spaceID, err, c.want)
					}
				})
			}
		}
		if o := firstOccurrence(t, facade, id); o.Cancelled || o.Rescheduled {
			t.Fatalf("refused writes changed the occurrence: %+v", o)
		}
	})

	t.Run("SetExtensionDataValidationIsAnErrorNotAPanic", func(t conformanceT) {
		facade := newFacade(t)
		id := create(t, facade, "create-extension")
		valid := json.RawMessage(`{"v":1}`)
		for name, c := range map[string]struct {
			spaceID, happeningID, extensionID string
			data                              json.RawMessage
		}{
			"malformed space":     {"bad-space", id, "consumer", valid},
			"malformed happening": {space, "a/b", "consumer", valid},
			"no happening":        {space, "", "consumer", valid},
			"no extension":        {space, id, "", valid},
			"blank extension":     {space, id, "  ", valid},
			"invalid JSON":        {space, id, "consumer", json.RawMessage(`{"v":`)},
			"numeric array":       {space, id, "consumer", json.RawMessage(`[123,125]`)},
			"string":              {space, id, "consumer", json.RawMessage(`"{}"`)},
			"null":                {space, id, "consumer", json.RawMessage(`null`)},
		} {
			withoutPanic(t, name, func() {
				if err := facade.SetExtensionData(ctx, c.spaceID, c.happeningID, c.extensionID, c.data); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) {
					t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
				}
			})
		}
	})

	t.Run("SlotsInDSTGapAndFold", func(t conformanceT) {
		facade := newFacade(t)
		request := ConformanceRecurringRequest("create-night")
		request.StartDate = "2026-03-01"
		request.Slots[0].Weekdays = []calendariusmodels.WeekdayCode{calendariusmodels.Sunday}
		request.Slots[0].Start = "01:30"
		created, err := facade.CreateRecurringHappening(ctx, user, space, request)
		if err != nil {
			t.Fatalf("CreateRecurringHappening() error = %v", err)
		}
		for name, c := range map[string]struct{ from, want time.Time }{
			// 2026-03-29 01:00-02:00 does not exist in Dublin: 01:30 moves forward to 02:30 IST.
			"gap": {time.Date(2026, time.March, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, time.March, 29, 1, 30, 0, 0, time.UTC)},
			// 2026-10-25 01:30 is ambiguous: the earlier (IST) instant wins.
			"fold": {time.Date(2026, time.October, 24, 0, 0, 0, 0, time.UTC), time.Date(2026, time.October, 25, 0, 30, 0, 0, time.UTC)},
		} {
			occurrences, err := facade.ExpandOccurrences(ctx, space, created.HappeningID, "", c.from, c.from.AddDate(0, 0, 2))
			if err != nil || len(occurrences) != 1 || !occurrences[0].Start.Equal(c.want) {
				t.Errorf("%s: occurrences = (%+v, %v), want start %v", name, occurrences, err, c.want)
			}
		}
	})
}
