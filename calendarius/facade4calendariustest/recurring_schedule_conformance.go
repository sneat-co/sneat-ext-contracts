package facade4calendariustest

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// RecurringScheduleConformanceUserID is a member of
// RecurringScheduleConformanceSpaceID; RecurringScheduleConformanceOutsiderID
// is not. A harness must seed them before returning the facade.
const (
	RecurringScheduleConformanceUserID     = "user1"
	RecurringScheduleConformanceOutsiderID = "outsider"
	RecurringScheduleConformanceSpaceID    = "space1"
)

// ConformanceReservationResource is the contact the conformance reservations
// hold, in the conformance Space. ConformanceReservationContactIDs lists the
// contacts the conformance Space must hold; any other contact ID is missing.
var ConformanceReservationResource = coretypes.ItemRef{ExtID: "contactus", Collection: "contacts", ItemID: "c_ana"}

// ConformanceReservationContactIDs are the contacts newFacade must seed in
// RecurringScheduleConformanceSpaceID.
var ConformanceReservationContactIDs = []string{"c_ana", "c_bob"}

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
// each subtest, with the conformance user/space/outsider fixtures and the
// ConformanceReservationContactIDs contacts seeded.
func RunRecurringScheduleFacadeConformance(
	t *testing.T,
	newFacade func(t *testing.T) facade4calendarius.RecurringScheduleFacade,
) {
	t.Helper()
	ctx := context.Background()
	const user, space = RecurringScheduleConformanceUserID, RecurringScheduleConformanceSpaceID
	dublin, _ := time.LoadLocation("Europe/Dublin")
	// Thursdays 2026-10-22 (IST, UTC+1) and 2026-10-29 (GMT, UTC+0) straddle
	// the 2026-10-25 Dublin DST end.
	from := time.Date(2026, time.October, 20, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, time.November, 3, 0, 0, 0, 0, time.UTC)

	create := func(t *testing.T, facade facade4calendarius.RecurringScheduleFacade, requestID string) string {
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
	expand := func(t *testing.T, facade facade4calendarius.RecurringScheduleFacade, happeningID string) []calendariusmodels.Occurrence {
		t.Helper()
		occurrences, err := facade.ExpandOccurrences(ctx, space, happeningID, "", from, to)
		if err != nil {
			t.Fatalf("ExpandOccurrences() error = %v", err)
		}
		return occurrences
	}

	t.Run("CreateIsIdempotentAndConflictsOnChangedPayload", func(t *testing.T) {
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

	t.Run("CreateRejectsInvalidTimeZoneAndOutsider", func(t *testing.T) {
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

	t.Run("ExpansionKeepsWallClockAcrossDSTWithStableIdentity", func(t *testing.T) {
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
			if local := o.Start.In(dublin); local.Hour() != 18 || local.Format(time.DateOnly) != wantDate ||
				!o.OriginalStart.Equal(o.Start) || o.End.Sub(o.Start) != time.Hour {
				t.Fatalf("occurrence[%d] timing = %+v", i, o)
			}
		}
		if occurrences[0].Start.UTC().Hour() != 17 || occurrences[1].Start.UTC().Hour() != 18 {
			t.Fatalf("UTC instants ignore DST: %v, %v", occurrences[0].Start, occurrences[1].Start)
		}
	})

	t.Run("CancelAndRescheduleOccurrences", func(t *testing.T) {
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
		if o := expand(t, facade, id)[0]; o.Cancelled || !o.Start.Equal(reinstated) {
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

	t.Run("OccurrenceMutationErrors", func(t *testing.T) {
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
			{"too far", facade.RescheduleOccurrence(ctx, user, space, id, "0", "2026-10-22", from.AddDate(0, 3, 0), "r6"), calendariusmodels.ErrInvalidRecurringRequest},
			{"outsider", facade.CancelOccurrence(ctx, RecurringScheduleConformanceOutsiderID, space, id, "0", "2026-10-22", "", "r7"), facade4calendarius.ErrEventHappeningUnauthorized},
			{"duplicate participants", facade.SetParticipants(ctx, user, space, id, []string{"a", "a"}, "r8"), calendariusmodels.ErrInvalidRecurringRequest},
		}
		for _, check := range checks {
			if !errors.Is(check.err, check.want) {
				t.Errorf("%s: error = %v, want %v", check.name, check.err, check.want)
			}
		}
	})

	t.Run("SetParticipantsAndCancelHappening", func(t *testing.T) {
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
	t.Run("LateRetryNeverUndoesNewerChange", func(t *testing.T) {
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
		if o := expand(t, facade, id)[0]; o.Cancelled || !o.Start.Equal(moved) {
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

	t.Run("RescheduleRejectsUnstorableStarts", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, "create-unstorable")
		// 2026-10-25 01:30 occurs twice in Dublin: 00:30Z (IST) then 01:30Z (GMT).
		for name, start := range map[string]time.Time{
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
		if o := expand(t, facade, id)[0]; !o.Start.Equal(first) {
			t.Fatalf("fold reschedule = %+v, want %v", o, first)
		}
	})

	t.Run("MoveIntoWindowThenCancel", func(t *testing.T) {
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
		if o := expand(t, facade, id)[0]; o.LocalDate != "2026-10-15" || !o.Cancelled || !o.Rescheduled || !o.Start.Equal(moved) {
			t.Fatalf("cancel after reschedule = %+v", o)
		}
	})

	t.Run("SlotsInDSTGapAndFold", func(t *testing.T) {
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

	reservation := func(hour, minute, minutes int, holder, requestID string) calendariusmodels.SlotReservation {
		return calendariusmodels.SlotReservation{
			StartsAt: time.Date(2026, time.October, 22, hour, minute, 0, 0, dublin),
			Minutes:  minutes, Resource: ConformanceReservationResource, Holder: holder, RequestID: requestID,
		}
	}
	otherResource := func(r calendariusmodels.SlotReservation) calendariusmodels.SlotReservation {
		r.Resource.ItemID = "c_bob"
		return r
	}

	t.Run("ReserveSlotRefusesOtherHoldersOverlap", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, "create-reserve")
		reserve := func(r calendariusmodels.SlotReservation) error {
			return facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-22", r)
		}
		a1 := reservation(18, 0, 30, "sessions/a", "a1")
		for range 2 { // an identical repeat is a no-op
			if err := reserve(a1); err != nil {
				t.Fatalf("ReserveSlot(a1) error = %v", err)
			}
		}
		nextDay := reservation(18, 0, 30, "sessions/b", "b1")
		nextDay.StartsAt = nextDay.StartsAt.AddDate(0, 0, 1)
		withSeconds := reservation(19, 0, 30, "sessions/b", "b1")
		withSeconds.StartsAt = withSeconds.StartsAt.Add(time.Second)
		noResource := reservation(19, 0, 30, "sessions/b", "b1")
		noResource.Resource.ItemID = ""
		unknownContact := reservation(19, 0, 30, "sessions/b", "b1")
		unknownContact.Resource.ItemID = "c_nobody"
		for name, c := range map[string]struct {
			r    calendariusmodels.SlotReservation
			want error
		}{
			"identical interval":          {reservation(18, 0, 30, "sessions/b", "b1"), facade4calendarius.ErrSlotTaken},
			"partial overlap":             {reservation(18, 15, 30, "sessions/b", "b1"), facade4calendarius.ErrSlotTaken},
			"covering":                    {reservation(17, 0, 120, "sessions/b", "b1"), facade4calendarius.ErrSlotTaken},
			"same request, new interval":  {reservation(18, 0, 45, "sessions/a", "a1"), facade4calendarius.ErrRequestIDConflict},
			"same request, new resource":  {otherResource(reservation(18, 0, 30, "sessions/a", "a1")), facade4calendarius.ErrRequestIDConflict},
			"unknown contact":             {unknownContact, calendariusmodels.ErrInvalidRecurringRequest},
			"reserved request ID":         {reservation(19, 0, 30, "sessions/b", calendariusmodels.RecurringRequestIDReservedPrefix+"b1"), calendariusmodels.ErrInvalidRecurringRequest},
			"crosses midnight":            {reservation(23, 50, 20, "sessions/b", "b1"), calendariusmodels.ErrInvalidRecurringRequest},
			"starts on another local day": {nextDay, calendariusmodels.ErrInvalidRecurringRequest},
			"seconds":                     {withSeconds, calendariusmodels.ErrInvalidRecurringRequest},
			"no holder":                   {reservation(19, 0, 30, "", "b1"), calendariusmodels.ErrInvalidRecurringRequest},
			"no resource":                 {noResource, calendariusmodels.ErrInvalidRecurringRequest},
		} {
			if err := reserve(c.r); !errors.Is(err, c.want) {
				t.Errorf("%s: error = %v, want %v", name, err, c.want)
			}
		}
		// Adjacent intervals do not overlap, the holder may overlap itself, an
		// end at exactly the next local midnight is on the day, and another
		// resource is not blocked.
		a2 := reservation(18, 0, 15, "sessions/a", "a2")
		b1 := reservation(18, 30, 30, "sessions/b", "b1")
		c1 := reservation(23, 30, 30, "sessions/c", "c1")
		d1 := otherResource(reservation(18, 0, 30, "sessions/d", "d1"))
		for _, r := range []calendariusmodels.SlotReservation{b1, a2, c1, d1} {
			if err := reserve(r); err != nil {
				t.Fatalf("ReserveSlot(%s/%s) error = %v", r.Holder, r.RequestID, err)
			}
		}
		occurrences := expand(t, facade, id)
		got := occurrences[0].Reservations
		if occurrences[0].LocalDate != "2026-10-22" || len(got) != 5 || occurrences[0].Cancelled || occurrences[0].Rescheduled ||
			got[0].RequestID != "a1" || got[1].RequestID != "a2" || got[2].RequestID != "d1" || got[3].RequestID != "b1" || got[4].RequestID != "c1" ||
			!got[0].StartsAt.Equal(a1.StartsAt) || got[0].Minutes != 30 || got[0].Holder != "sessions/a" ||
			got[0].Resource != ConformanceReservationResource || got[2].Resource.ItemID != "c_bob" {
			t.Fatalf("reserved occurrence = %+v", occurrences[0])
		}
		if occurrences[1].Reservations != nil {
			t.Fatalf("unreserved occurrence = %+v", occurrences[1])
		}
	})

	t.Run("ReservationsBlockTheResourceAcrossHappeningsSlotsAndDays", func(t *testing.T) {
		facade := newFacade(t)
		first := create(t, facade, "create-resource-1")
		second := create(t, facade, "create-resource-2")
		twoSlots := ConformanceRecurringRequest("create-resource-3")
		twoSlots.Slots = append(twoSlots.Slots, calendariusmodels.RecurringWeeklySlot{
			ID: "late", Weekdays: []calendariusmodels.WeekdayCode{calendariusmodels.Thursday}, Start: "18:30", DurationMinutes: 60,
		})
		created, err := facade.CreateRecurringHappening(ctx, user, space, twoSlots)
		if err != nil {
			t.Fatalf("CreateRecurringHappening(two slots) error = %v", err)
		}
		// Thursday 18:00 in Dublin (IST, 17:00Z) is Friday 06:00 in Auckland
		// (NZDT): the same instant lies on the next day's record.
		auckland := ConformanceRecurringRequest("create-resource-4")
		auckland.TimeZone = "Pacific/Auckland"
		auckland.Slots[0].Weekdays = []calendariusmodels.WeekdayCode{calendariusmodels.Friday}
		auckland.Slots[0].Start = "06:00"
		nz, err := facade.CreateRecurringHappening(ctx, user, space, auckland)
		if err != nil {
			t.Fatalf("CreateRecurringHappening(Auckland) error = %v", err)
		}

		held := reservation(18, 0, 30, "sessions/a", "a1")
		if err = facade.ReserveSlot(ctx, user, space, first, "0", "2026-10-22", held); err != nil {
			t.Fatalf("ReserveSlot(first) error = %v", err)
		}
		inAuckland := held
		inAuckland.Holder, inAuckland.RequestID = "sessions/b", "b1"
		for name, c := range map[string]struct {
			happeningID, slotID, localDate string
			r                              calendariusmodels.SlotReservation
		}{
			"another happening": {second, "0", "2026-10-22", reservation(18, 15, 30, "sessions/b", "b1")},
			"another slot":      {created.HappeningID, "late", "2026-10-22", reservation(18, 20, 30, "sessions/b", "b1")},
			"next day record":   {nz.HappeningID, "0", "2026-10-23", inAuckland},
		} {
			if err = facade.ReserveSlot(ctx, user, space, c.happeningID, c.slotID, c.localDate, c.r); !errors.Is(err, facade4calendarius.ErrSlotTaken) {
				t.Errorf("%s: error = %v, want ErrSlotTaken", name, err)
			}
			if err = facade.ReserveSlot(ctx, user, space, c.happeningID, c.slotID, c.localDate, otherResource(c.r)); err != nil {
				t.Errorf("%s, another resource: error = %v", name, err)
			}
		}
		// The holder of the resource may hold it on another happening too.
		mine := reservation(18, 0, 30, "sessions/a", "a2")
		if err = facade.ReserveSlot(ctx, user, space, second, "0", "2026-10-22", mine); err != nil {
			t.Fatalf("ReserveSlot(same holder elsewhere) error = %v", err)
		}
	})

	t.Run("ReservationsBlockTheResourceTwoDayRecordsApart", func(t *testing.T) {
		facade := newFacade(t)
		// 2026-12-21 10:15Z-10:45Z is Sunday Dec 20 23:15 in Pacific/Pago_Pago
		// (UTC-11) and Tuesday Dec 22 00:15 in Pacific/Kiritimati (UTC+14).
		pagoPago := ConformanceRecurringRequest("create-pago-pago")
		pagoPago.TimeZone = "Pacific/Pago_Pago"
		pagoPago.Slots[0].Weekdays = []calendariusmodels.WeekdayCode{calendariusmodels.Sunday}
		pagoPago.Slots[0].Start = "23:00"
		west, err := facade.CreateRecurringHappening(ctx, user, space, pagoPago)
		if err != nil {
			t.Fatalf("CreateRecurringHappening(Pago Pago) error = %v", err)
		}
		kiritimati := ConformanceRecurringRequest("create-kiritimati")
		kiritimati.TimeZone = "Pacific/Kiritimati"
		kiritimati.Slots[0].Weekdays = []calendariusmodels.WeekdayCode{calendariusmodels.Tuesday}
		kiritimati.Slots[0].Start = "00:00"
		east, err := facade.CreateRecurringHappening(ctx, user, space, kiritimati)
		if err != nil {
			t.Fatalf("CreateRecurringHappening(Kiritimati) error = %v", err)
		}
		hold := func(holder string) calendariusmodels.SlotReservation {
			return calendariusmodels.SlotReservation{
				StartsAt: time.Date(2026, time.December, 21, 10, 15, 0, 0, time.UTC), Minutes: 30,
				Resource: ConformanceReservationResource, Holder: holder, RequestID: "r1",
			}
		}
		if err = facade.ReserveSlot(ctx, user, space, west.HappeningID, "0", "2026-12-20", hold("sessions/a")); err != nil {
			t.Fatalf("ReserveSlot(Pago Pago) error = %v", err)
		}
		if err = facade.ReserveSlot(ctx, user, space, east.HappeningID, "0", "2026-12-22", hold("sessions/b")); !errors.Is(err, facade4calendarius.ErrSlotTaken) {
			t.Fatalf("ReserveSlot(Kiritimati) error = %v, want ErrSlotTaken", err)
		}
	})

	t.Run("ReleaseSlotReservationIsIdempotentAndFinal", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, "create-release")
		a1 := reservation(18, 0, 30, "sessions/a", "a1")
		if err := facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-22", a1); err != nil {
			t.Fatalf("ReserveSlot() error = %v", err)
		}
		b1 := reservation(18, 0, 30, "sessions/b", "b1")
		if err := facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-22", b1); !errors.Is(err, facade4calendarius.ErrSlotTaken) {
			t.Fatalf("ReserveSlot(taken) error = %v", err)
		}
		// Another holder's or another request's release leaves it in place.
		for _, other := range [][2]string{{"sessions/b", "a1"}, {"sessions/a", "a9"}} {
			if err := facade.ReleaseSlotReservation(ctx, user, space, id, "0", "2026-10-22", other[0], other[1]); err != nil {
				t.Fatalf("ReleaseSlotReservation(%v) error = %v", other, err)
			}
		}
		if got := expand(t, facade, id)[0].Reservations; len(got) != 1 {
			t.Fatalf("after foreign releases = %+v", got)
		}
		for range 2 { // releasing again is a no-op
			if err := facade.ReleaseSlotReservation(ctx, user, space, id, "0", "2026-10-22", "sessions/a", "a1"); err != nil {
				t.Fatalf("ReleaseSlotReservation() error = %v", err)
			}
		}
		// A late retry of the released reservation holds nothing.
		if err := facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-22", a1); err != nil {
			t.Fatalf("ReserveSlot(released retry) error = %v", err)
		}
		if got := expand(t, facade, id)[0].Reservations; got != nil {
			t.Fatalf("after release and late retry = %+v", got)
		}
		if err := facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-22", b1); err != nil {
			t.Fatalf("ReserveSlot(after release) error = %v", err)
		}
		// Reservations survive a cancel of the occurrence, and a closed
		// Happening still lets a holder release.
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", "2026-10-22", "", "cancel-reserved"); err != nil {
			t.Fatalf("CancelOccurrence() error = %v", err)
		}
		if o := expand(t, facade, id)[0]; !o.Cancelled || len(o.Reservations) != 1 {
			t.Fatalf("cancelled reserved occurrence = %+v", o)
		}
		if err := facade.CancelHappening(ctx, user, space, id, "closed", "close"); err != nil {
			t.Fatalf("CancelHappening() error = %v", err)
		}
		if err := facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-22", reservation(19, 0, 30, "sessions/c", "c1")); !errors.Is(err, facade4calendarius.ErrRecurringHappeningClosed) {
			t.Fatalf("ReserveSlot(closed) error = %v", err)
		}
		if err := facade.ReleaseSlotReservation(ctx, user, space, id, "0", "2026-10-22", "sessions/b", "b1"); err != nil {
			t.Fatalf("ReleaseSlotReservation(closed) error = %v", err)
		}
		if got := expand(t, facade, id)[0].Reservations; got != nil {
			t.Fatalf("after release on closed = %+v", got)
		}
	})

	t.Run("MalformedSpaceIDOrBlankUserIsAnErrorNotAPanic", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, "create-blank-user")
		held := reservation(18, 0, 30, "sessions/a", "a1")
		cases := []struct{ userID, spaceID, happeningID string }{
			{user, "bad-space", "h"},
			{"", space, id},
			{"  ", space, id},
		}
		for _, c := range cases {
			calls := map[string]func() error{
				"create": func() error {
					_, err := facade.CreateRecurringHappening(ctx, c.userID, c.spaceID, ConformanceRecurringRequest("create-bad-actor"))
					return err
				},
				"cancel occurrence": func() error {
					return facade.CancelOccurrence(ctx, c.userID, c.spaceID, c.happeningID, "0", "2026-10-22", "", "r1")
				},
				"reschedule": func() error {
					return facade.RescheduleOccurrence(ctx, c.userID, c.spaceID, c.happeningID, "0", "2026-10-22", held.StartsAt, "r1")
				},
				"participants": func() error { return facade.SetParticipants(ctx, c.userID, c.spaceID, c.happeningID, nil, "r1") },
				"cancel":       func() error { return facade.CancelHappening(ctx, c.userID, c.spaceID, c.happeningID, "closed", "r1") },
				"reserve": func() error {
					return facade.ReserveSlot(ctx, c.userID, c.spaceID, c.happeningID, "0", "2026-10-22", held)
				},
				"release": func() error {
					return facade.ReleaseSlotReservation(ctx, c.userID, c.spaceID, c.happeningID, "0", "2026-10-22", "sessions/a", "a1")
				},
			}
			for name, call := range calls {
				func() {
					defer func() {
						if p := recover(); p != nil {
							t.Errorf("%s by %q in %q: panicked: %v", name, c.userID, c.spaceID, p)
						}
					}()
					if err := call(); err == nil {
						t.Errorf("%s by %q in %q: no error", name, c.userID, c.spaceID)
					}
				}()
			}
		}
	})

	t.Run("SlotReservationErrors", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, "create-reserve-errors")
		ok := reservation(18, 0, 30, "sessions/a", "r1")
		notThursday := ok
		notThursday.StartsAt = notThursday.StartsAt.AddDate(0, 0, 1)
		checks := []struct {
			name string
			err  error
			want error
		}{
			{"unknown slot", facade.ReserveSlot(ctx, user, space, id, "9", "2026-10-22", ok), facade4calendarius.ErrRecurringHappeningNotFound},
			{"unknown happening", facade.ReserveSlot(ctx, user, space, "missing", "0", "2026-10-22", ok), facade4calendarius.ErrRecurringHappeningNotFound},
			{"not an occurrence", facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-23", notThursday), facade4calendarius.ErrOccurrenceNotFound},
			{"bad date", facade.ReserveSlot(ctx, user, space, id, "0", "22-10-2026", ok), calendariusmodels.ErrInvalidRecurringRequest},
			{"outsider", facade.ReserveSlot(ctx, RecurringScheduleConformanceOutsiderID, space, id, "0", "2026-10-22", ok), facade4calendarius.ErrEventHappeningUnauthorized},
			{"release unknown happening", facade.ReleaseSlotReservation(ctx, user, space, "missing", "0", "2026-10-22", "sessions/a", "r1"), nil},
			{"release no holder", facade.ReleaseSlotReservation(ctx, user, space, id, "0", "2026-10-22", "", "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			{"release no request ID", facade.ReleaseSlotReservation(ctx, user, space, id, "0", "2026-10-22", "sessions/a", ""), calendariusmodels.ErrInvalidRecurringRequest},
			{"release bad date", facade.ReleaseSlotReservation(ctx, user, space, id, "0", "22-10-2026", "sessions/a", "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			{"release outsider", facade.ReleaseSlotReservation(ctx, RecurringScheduleConformanceOutsiderID, space, id, "0", "2026-10-22", "sessions/a", "r1"), facade4calendarius.ErrEventHappeningUnauthorized},
		}
		for _, check := range checks {
			if !errors.Is(check.err, check.want) {
				t.Errorf("%s: error = %v, want %v", check.name, check.err, check.want)
			}
		}
	})
}
