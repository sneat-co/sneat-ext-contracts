package calendariusmodels

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func validRecurringRequest() CreateRecurringHappeningRequest {
	return CreateRecurringHappeningRequest{
		RequestID: "r1",
		Kind:      RecurringKindAvailability,
		Title:     "Availability",
		TimeZone:  "America/New_York",
		StartDate: "2026-03-01",
		Slots: []RecurringWeeklySlot{
			{Weekdays: []WeekdayCode{Monday, Wednesday}, Start: "09:00", DurationMinutes: 120},
			{ID: "evening", Weekdays: []WeekdayCode{Friday}, Start: "18:30", DurationMinutes: 20},
		},
		Participants: []string{"m1", "u1"},
		Extensions:   map[string]json.RawMessage{"commitius": json.RawMessage(`{"a":1}`)},
	}
}

func TestCreateRecurringHappeningRequest_Validate(t *testing.T) {
	if err := validRecurringRequest().Validate(); err != nil {
		t.Fatalf("valid request: %v", err)
	}
	if got := validRecurringRequest().SlotID(0); got != "0" {
		t.Fatalf("SlotID(0) = %q", got)
	}
	if got := validRecurringRequest().SlotID(1); got != "evening" {
		t.Fatalf("SlotID(1) = %q", got)
	}
	cases := map[string]func(r *CreateRecurringHappeningRequest){
		"request ID":        func(r *CreateRecurringHappeningRequest) { r.RequestID = " " },
		"kind":              func(r *CreateRecurringHappeningRequest) { r.Kind = "event" },
		"title":             func(r *CreateRecurringHappeningRequest) { r.Title = strings.Repeat("x", RecurringTitleMaxBytes+1) },
		"empty zone":        func(r *CreateRecurringHappeningRequest) { r.TimeZone = "" },
		"local zone":        func(r *CreateRecurringHappeningRequest) { r.TimeZone = "Local" },
		"unknown zone":      func(r *CreateRecurringHappeningRequest) { r.TimeZone = "Mars/Olympus" },
		"start date":        func(r *CreateRecurringHappeningRequest) { r.StartDate = "2026-13-01" },
		"no slots":          func(r *CreateRecurringHappeningRequest) { r.Slots = nil },
		"slot ID":           func(r *CreateRecurringHappeningRequest) { r.Slots[1].ID = "a/b" },
		"duplicate slot ID": func(r *CreateRecurringHappeningRequest) { r.Slots[1].ID = "0" },
		"no weekdays":       func(r *CreateRecurringHappeningRequest) { r.Slots[0].Weekdays = nil },
		"unknown weekday":   func(r *CreateRecurringHappeningRequest) { r.Slots[0].Weekdays = []WeekdayCode{"xx"} },
		"duplicate weekday": func(r *CreateRecurringHappeningRequest) { r.Slots[0].Weekdays = []WeekdayCode{Monday, Monday} },
		"start":             func(r *CreateRecurringHappeningRequest) { r.Slots[0].Start = "9:00" },
		"start hour":        func(r *CreateRecurringHappeningRequest) { r.Slots[0].Start = "25:00" },
		"duration":          func(r *CreateRecurringHappeningRequest) { r.Slots[0].DurationMinutes = 0 },
		"long duration":     func(r *CreateRecurringHappeningRequest) { r.Slots[0].DurationMinutes = RecurringDurationMaxMinutes + 1 },
		"participant":       func(r *CreateRecurringHappeningRequest) { r.Participants = []string{""} },
		"dup participant":   func(r *CreateRecurringHappeningRequest) { r.Participants = []string{"a", "a"} },
		"too many":          func(r *CreateRecurringHappeningRequest) { r.Participants = make([]string, RecurringParticipantsMax+1) },
		"extension ID": func(r *CreateRecurringHappeningRequest) {
			r.Extensions = map[string]json.RawMessage{"": json.RawMessage(`{}`)}
		},
		"extension not object": func(r *CreateRecurringHappeningRequest) {
			r.Extensions = map[string]json.RawMessage{"x": json.RawMessage(`[1]`)}
		},
	}
	for name, mutate := range cases {
		request := validRecurringRequest()
		mutate(&request)
		if err := request.Validate(); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
		}
	}
}

func TestCreateRecurringHappeningRequest_Fingerprint(t *testing.T) {
	a, b := validRecurringRequest(), validRecurringRequest()
	b.Extensions = map[string]json.RawMessage{"commitius": json.RawMessage(`{ "a" : 1 }`)}
	if a.Fingerprint() != b.Fingerprint() {
		t.Fatal("whitespace-only extension differences must not change the fingerprint")
	}
	b.Title = "Other"
	if a.Fingerprint() == b.Fingerprint() {
		t.Fatal("a changed title must change the fingerprint")
	}
}

func TestWeekdayCode_GoWeekday(t *testing.T) {
	want := map[WeekdayCode]time.Weekday{
		Monday: time.Monday, Tuesday: time.Tuesday, Wednesday: time.Wednesday, Thursday: time.Thursday,
		Friday: time.Friday, Saturday: time.Saturday, Sunday: time.Sunday,
	}
	for code, weekday := range want {
		if got, ok := code.GoWeekday(); !ok || got != weekday {
			t.Errorf("%s = %v, %v", code, got, ok)
		}
	}
	if _, ok := WeekdayCode("xx").GoWeekday(); ok {
		t.Error("unknown code must not map")
	}
}

func TestResolveLocalTime_DST(t *testing.T) {
	newYork, _ := time.LoadLocation("America/New_York")
	dublin, _ := time.LoadLocation("Europe/Dublin")
	cases := []struct {
		name    string
		loc     *time.Location
		y       int
		m       time.Month
		d, h, n int
		wantUTC time.Time
	}{
		{"NY normal winter", newYork, 2026, time.January, 5, 9, 0, time.Date(2026, time.January, 5, 14, 0, 0, 0, time.UTC)},
		{"NY spring gap moves forward", newYork, 2026, time.March, 8, 2, 30, time.Date(2026, time.March, 8, 7, 30, 0, 0, time.UTC)},
		{"NY after spring", newYork, 2026, time.March, 8, 9, 0, time.Date(2026, time.March, 8, 13, 0, 0, 0, time.UTC)},
		{"NY fall fold takes earlier", newYork, 2026, time.November, 1, 1, 30, time.Date(2026, time.November, 1, 5, 30, 0, 0, time.UTC)},
		{"NY after fall", newYork, 2026, time.November, 1, 9, 0, time.Date(2026, time.November, 1, 14, 0, 0, 0, time.UTC)},
		{"Dublin spring gap moves forward", dublin, 2026, time.March, 29, 1, 30, time.Date(2026, time.March, 29, 1, 30, 0, 0, time.UTC)},
		{"Dublin summer", dublin, 2026, time.July, 2, 18, 0, time.Date(2026, time.July, 2, 17, 0, 0, 0, time.UTC)},
		{"Dublin fall fold takes earlier", dublin, 2026, time.October, 25, 1, 30, time.Date(2026, time.October, 25, 0, 30, 0, 0, time.UTC)},
		{"Dublin winter", dublin, 2026, time.October, 29, 18, 0, time.Date(2026, time.October, 29, 18, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		got := ResolveLocalTime(c.y, c.m, c.d, c.h, c.n, c.loc)
		if !got.Equal(c.wantUTC) {
			t.Errorf("%s: got %v (%v), want %v", c.name, got.UTC(), got, c.wantUTC)
		}
		if got.Location() != c.loc {
			t.Errorf("%s: location = %v", c.name, got.Location())
		}
	}
}

func TestRecurringValidators(t *testing.T) {
	if err := ValidateRecurringRequestID(strings.Repeat("x", RecurringRequestIDMaxBytes+1)); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Fatalf("long request ID: %v", err)
	}
	for _, requestID := range []string{"r\xff", "r\x00", "r\n1", " r1", "r1 ", "\u00a0r1"} {
		if err := ValidateRecurringRequestID(requestID); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("ValidateRecurringRequestID(%q) = %v, want ErrInvalidRecurringRequest", requestID, err)
		}
	}
	for _, requestID := range []string{"cm-op-1", "r 1", "заказ-1", "rs123@2026-10-22T17:00:00Z"} {
		if err := ValidateRecurringRequestID(requestID); err != nil {
			t.Errorf("ValidateRecurringRequestID(%q) = %v", requestID, err)
		}
	}
	if err := ValidateRecurringParticipants(nil); err != nil {
		t.Fatalf("empty participants: %v", err)
	}
	if loc, err := LoadRecurringTimeZone("Europe/Dublin"); err != nil || loc.String() != "Europe/Dublin" {
		t.Fatalf("LoadRecurringTimeZone = %v, %v", loc, err)
	}
}

func TestFingerprintNormalisesDefaultSlotIDs(t *testing.T) {
	a, b := validRecurringRequest(), validRecurringRequest()
	b.Slots[0].ID = "0"
	if a.Fingerprint() != b.Fingerprint() {
		t.Fatal(`slot ID "" and its default "0" must fingerprint equally`)
	}
}

func TestValidateOccurrenceStart(t *testing.T) {
	newYork, _ := time.LoadLocation("America/New_York")
	for name, start := range map[string]time.Time{
		"zero":        {},
		"year zero":   time.Date(0, time.May, 1, 9, 0, 0, 0, time.UTC),
		"five digits": time.Date(10000, time.May, 1, 9, 0, 0, 0, time.UTC),
		"seconds":     time.Date(2026, time.May, 1, 9, 0, 1, 0, newYork),
		"nanos":       time.Date(2026, time.May, 1, 9, 0, 0, 5, newYork),
		"fold second": time.Date(2026, time.November, 1, 6, 30, 0, 0, time.UTC), // 01:30 EST
	} {
		if err := ValidateOccurrenceStart(start, newYork); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	for name, start := range map[string]time.Time{
		"normal":     time.Date(2026, time.May, 1, 9, 0, 0, 0, newYork),
		"fold first": time.Date(2026, time.November, 1, 5, 30, 0, 0, time.UTC), // 01:30 EDT
	} {
		if err := ValidateOccurrenceStart(start, newYork); err != nil {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	// The date is persisted in the slot's zone, where the year can differ.
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	utcLastYear := time.Date(9999, time.December, 31, 23, 0, 0, 0, time.UTC)
	if err := ValidateOccurrenceStart(utcLastYear, tokyo); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("local five-digit year: error = %v", err)
	}
	for _, year := range []int{1, 9999} {
		if err := ValidateOccurrenceStart(time.Date(year, time.January, 1, 0, 1, 0, 0, time.UTC), time.UTC); err != nil {
			t.Errorf("representable year %d: error = %v", year, err)
		}
	}
}

func TestValidateOccurrenceStartUsesSlotLocalSeconds(t *testing.T) {
	dublin, err := time.LoadLocation("Europe/Dublin")
	if err != nil {
		t.Fatal(err)
	}
	localMinute := time.Date(1900, time.January, 2, 12, 0, 0, 0, dublin)
	if utc := localMinute.UTC().Format(time.RFC3339); utc != "1900-01-02T12:25:21Z" {
		t.Fatalf("test fixture: UTC start = %s", utc)
	}
	// An exact UTC minute is between local minutes under Dublin's old offset.
	utcMinute := localMinute.UTC().Truncate(time.Minute)
	for _, representation := range []*time.Location{time.UTC, dublin} {
		if err := ValidateOccurrenceStart(localMinute.In(representation), dublin); err != nil {
			t.Errorf("local minute expressed in %s: %v", representation, err)
		}
		if err := ValidateOccurrenceStart(utcMinute.In(representation), dublin); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("unaligned instant expressed in %s: error = %v, want ErrInvalidRecurringRequest", representation, err)
		}
	}
}

func TestValidateOccurrenceEnd(t *testing.T) {
	dublin, err := time.LoadLocation("Europe/Dublin")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, time.October, 25, 0, 30, 0, 0, time.UTC)
	for _, end := range []time.Time{first, first.Add(time.Hour)} {
		if err := ValidateOccurrenceEnd(end, dublin); err != nil {
			t.Errorf("fold end %v: %v", end, err)
		}
	}
	last := time.Date(9999, time.December, 31, 23, 30, 0, 0, dublin)
	if err := ValidateOccurrenceEnd(last.Add(time.Hour), dublin); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("unrepresentable end: error = %v, want ErrInvalidRecurringRequest", err)
	}
}

func TestAppendRequestID(t *testing.T) {
	var history []string
	for i := range RecurringRequestIDHistoryMin + 5 {
		history = AppendRequestID(history, strings.Repeat("r", i+1))
	}
	if len(history) != RecurringRequestIDHistoryMin || history[0] != strings.Repeat("r", 6) {
		t.Fatalf("history = %d items, first %q", len(history), history[0])
	}
}

func TestRecurringMutationOptionsValidate(t *testing.T) {
	if err := (RecurringMutationOptions{}).Validate(); err != nil {
		t.Fatalf("zero options: %v", err)
	}
	for version, valid := range map[int64]bool{
		-1: false, 0: true, 1: true, EventHappeningMaxSafeInteger: true, EventHappeningMaxSafeInteger + 1: false,
	} {
		err := RecurringMutationOptions{ExpectedVersion: &version}.Validate()
		if valid && err != nil || !valid && !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("expectedVersion %d: error = %v, want valid=%v", version, err, valid)
		}
	}
}
