package calendariusmodels

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/crediterra/money"
)

func TestEventHappeningSpecInvalidCases(t *testing.T) {
	type spec = EventHappeningSpec
	unscheduled := func(s *spec) { *s = spec{Title: "Picnic"} }
	runInvalidCases(t, scheduledEventSpec, spec.Validate, map[string]invalidCase[spec]{
		"title":                 {"title is required", func(s *spec) { s.Title = "" }},
		"title whitespace":      {"title must not have leading or trailing whitespace", func(s *spec) { s.Title = " Picnic" }},
		"date encoding":         {"date must be valid UTF-8", func(s *spec) { s.Date = invalidUTF8 }},
		"date":                  {"date must be ISO date", func(s *spec) { s.Date = "2026-02-30" }},
		"time encoding":         {"time must be valid UTF-8", func(s *spec) { s.Time = invalidUTF8 }},
		"time":                  {"time must be 24-hour HH:MM", func(s *spec) { s.Time = "noon" }},
		"zone whitespace":       {"timeZone must not have leading", func(s *spec) { s.TimeZone = " UTC" }},
		"zone Local":            {"not Local", func(s *spec) { s.TimeZone = "Local" }},
		"zone unknown":          {"timeZone must be an IANA TZDB name", func(s *spec) { s.TimeZone = "Mars/Olympus" }},
		"offset encoding":       {"utcOffset must be valid UTF-8", func(s *spec) { s.UTCOffset = invalidUTF8 }},
		"offset format":         {"utcOffset: must use ±HH:MM", func(s *spec) { s.UTCOffset = "+1:00" }},
		"offset hour digits":    {"real UTC offset", func(s *spec) { s.UTCOffset = "+0x:00" }},
		"offset minute digits":  {"real UTC offset", func(s *spec) { s.UTCOffset = "+01:x0" }},
		"offset minutes":        {"real UTC offset", func(s *spec) { s.UTCOffset = "+01:60" }},
		"offset maximum":        {"real UTC offset", func(s *spec) { s.UTCOffset = "+14:01" }},
		"end date":              {"endDate must be ISO date", func(s *spec) { s.EndDate = "tomorrow" }},
		"end time":              {"endTime must be 24-hour HH:MM", func(s *spec) { s.EndTime = "24:00" }},
		"end offset":            {"endUTCOffset: must use ±HH:MM", func(s *spec) { s.EndUTCOffset = "Z" }},
		"location":              {"location exceeds maximum UTF-8 byte length 200", func(s *spec) { s.Location = strings.Repeat("a", 201) }},
		"description":           {"description must be valid UTF-8", func(s *spec) { s.Description = invalidUTF8 }},
		"duration":              {"durationMinutes must be between", func(s *spec) { s.DurationMinutes = -1 }},
		"no zone":               {"timeZone is required", func(s *spec) { s.TimeZone = "" }},
		"no offset":             {"utcOffset is required", func(s *spec) { s.UTCOffset = "" }},
		"offset without time":   {"utcOffset requires both date and time", func(s *spec) { s.Time = "" }},
		"end date only":         {"endDate requires endTime", func(s *spec) { s.EndTime, s.EndUTCOffset, s.EndDate = "", "", "2026-08-01" }},
		"end offset only":       {"endUTCOffset requires endTime", func(s *spec) { s.EndTime = "" }},
		"end without start":     {"endTime requires both date and time", func(s *spec) { unscheduled(s); s.EndTime = "14:00" }},
		"no end offset":         {"endUTCOffset is required with endTime", func(s *spec) { s.EndUTCOffset = "" }},
		"duration only":         {"durationMinutes requires both date and time", func(s *spec) { unscheduled(s); s.DurationMinutes = 1 }},
		"end and duration":      {"mutually exclusive", func(s *spec) { s.DurationMinutes = 1 }},
		"start offset mismatch": {`start local time is invalid: local time/offset does not exist in IANA zone "Europe/Dublin"`, func(s *spec) { s.UTCOffset = "+00:00" }},
		"end offset mismatch":   {"end local time is invalid", func(s *spec) { s.EndUTCOffset = "+02:00" }},
		"end before start":      {"end instant must be after start", func(s *spec) { s.EndTime = "12:30" }},
	})
}

func TestEventHappeningInstant(t *testing.T) {
	got, err := eventHappeningInstant("2026-01-15", "22:30", "America/New_York", "-05:00")
	if want := time.Date(2026, 1, 16, 3, 30, 0, 0, time.UTC); err != nil || got != want {
		t.Fatalf("eventHappeningInstant() = %v, %v, want %v", got, err, want)
	}
	_, err = eventHappeningInstant("2026-01-15", "25:00", "UTC", "+00:00")
	assertRejected(t, err, "hour out of range")
	_, err = eventHappeningInstant("2026-01-15", "22:30", "Mars/Olympus", "+00:00")
	assertRejected(t, err, "unknown time zone")
}

func validEventProjection() EventHappening {
	spec := scheduledEventSpec()
	return EventHappening{
		ID: "event1", Type: EventHappeningTypeSingle, Kind: EventHappeningKindEvent, Version: 1,
		Title: spec.Title, Date: spec.Date, Time: spec.Time, TimeZone: spec.TimeZone, UTCOffset: spec.UTCOffset,
		EndTime: spec.EndTime, EndUTCOffset: spec.EndUTCOffset, Location: spec.Location,
		Status: EventHappeningStatusActive, CreatedBy: "user1", CreatedAt: time.Unix(1, 0).UTC(),
	}
}

func TestEventHappeningMutationInvalidCases(t *testing.T) {
	type mutation = EventHappeningMutation
	weekly := func(m *mutation) {
		m.Event.Type, m.Event.Recurrence = EventHappeningTypeRecurring, &EventHappeningRecurrence{Repeats: "weekly"}
	}
	runInvalidCases(t, func() mutation {
		return mutation{Event: validEventProjection(), Disposition: EventHappeningCreated}
	}, mutation.Validate, map[string]invalidCase[mutation]{
		"disposition":          {`unknown disposition "deleted"`, func(m *mutation) { m.Disposition = "deleted" }},
		"id":                   {"id is required", func(m *mutation) { m.Event.ID = "" }},
		"type":                 {`unknown happening type ""`, func(m *mutation) { m.Event.Type = "" }},
		"single recurrence":    {"single Happening must not have recurrence", func(m *mutation) { weekly(m); m.Event.Type = EventHappeningTypeSingle }},
		"no recurrence":        {"recurring Happening requires recurrence", func(m *mutation) { m.Event.Type = EventHappeningTypeRecurring }},
		"repeats":              {`recurrence.repeats must be a recurring`, func(m *mutation) { weekly(m); m.Event.Recurrence.Repeats = "once" }},
		"recurring with dates": {"instead of a concrete single-event schedule", weekly},
		"kind":                 {`kind must be "event"`, func(m *mutation) { m.Event.Kind = "" }},
		"version":              {"version must be between", func(m *mutation) { m.Event.Version = 0 }},
		"status":               {`unknown status "gone"`, func(m *mutation) { m.Event.Status = "gone" }},
		"creator":              {"createdBy is required", func(m *mutation) { m.Event.CreatedBy = "" }},
		"no creation time":     {"createdAt is required", func(m *mutation) { m.Event.CreatedAt = time.Time{} }},
		"creation zone":        {"createdAt must use UTC", func(m *mutation) { m.Event.CreatedAt = m.Event.CreatedAt.In(time.FixedZone("zero", 0)) }},
		"prices":               {"prices[0] must not be nil", func(m *mutation) { m.Event.Prices = make([]*HappeningPrice, 1) }},
		"hierarchy":            {"hierarchy: childHappeningIDs[0] is required", func(m *mutation) { m.Event.Hierarchy.ChildHappeningIDs = []string{""} }},
		"participants":         {"participants[0] is empty or too long", func(m *mutation) { m.Event.ParticipantIDs = []string{""} }},
		"spec":                 {"title is required", func(m *mutation) { m.Event.Title = "" }},
	})
	recurring := EventHappeningMutation{Event: validEventProjection(), Disposition: EventHappeningReused}
	recurring.Event.Date, recurring.Event.Time, recurring.Event.UTCOffset, recurring.Event.EndTime, recurring.Event.EndUTCOffset = "", "", "", "", ""
	weekly(&recurring)
	if err := recurring.Validate(); err != nil {
		t.Fatalf("recurring projection: %v", err)
	}
}

func TestCreateEventHappeningRequestInvalidCases(t *testing.T) {
	type request = CreateEventHappeningRequest
	runInvalidCases(t, func() request { return request{RequestID: "request1", Spec: scheduledEventSpec()} }, request.Validate, map[string]invalidCase[request]{
		"request ID": {"requestID is required", func(r *request) { r.RequestID = "" }},
		"spec":       {"title is required", func(r *request) { r.Spec.Title = "" }},
		"type":       {`unknown happening type "series"`, func(r *request) { r.Type = "series" }},
		"prices":     {"prices[0].id is required", func(r *request) { r.WithHappeningPrices = validHappeningPrices(); r.Prices[0].ID = "" }},
	})
	_, err := CreateEventHappeningRequest{}.Fingerprint()
	assertRejected(t, err, "requestID is required")
}

func TestCreateFingerprintDistinguishesNilPrice(t *testing.T) {
	fingerprint := func(prices ...*HappeningPrice) string {
		t.Helper()
		got, err := CreateEventHappeningRequest{RequestID: "r", WithHappeningPrices: WithHappeningPrices{Prices: prices}}.Fingerprint()
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if absent, empty, none := fingerprint(nil), fingerprint(&HappeningPrice{}), fingerprint(); absent == empty || absent == none {
		t.Fatalf("nil price collides: nil=%s zero=%s none=%s", absent, empty, none)
	}
}

func TestUpdateEventHappeningRequestInvalidCases(t *testing.T) {
	type request = UpdateEventHappeningRequest
	runInvalidCases(t, func() request {
		spec := scheduledEventSpec()
		return request{
			RequestID: "request1", ExpectedVersion: 1, Title: &spec.Title, Date: &spec.Date, Time: &spec.Time, TimeZone: &spec.TimeZone,
			UTCOffset: &spec.UTCOffset, EndDate: &spec.EndDate, EndTime: &spec.EndTime, EndUTCOffset: &spec.EndUTCOffset,
			Location: &spec.Location, Description: &spec.Description, DurationMinutes: &spec.DurationMinutes, Participants: &[]string{"c1"},
		}
	}, request.Validate, map[string]invalidCase[request]{
		"request ID":   {"requestID is required", func(r *request) { r.RequestID = "" }},
		"version":      {"expectedVersion must be between", func(r *request) { r.ExpectedVersion = 0 }},
		"title":        {"title is required", func(r *request) { *r.Title = "" }},
		"date":         {"date must be ISO date", func(r *request) { *r.Date = "x" }},
		"time":         {"time must be 24-hour", func(r *request) { *r.Time = "x" }},
		"zone":         {"timeZone must be an IANA", func(r *request) { *r.TimeZone = "x" }},
		"offset":       {"utcOffset: must use", func(r *request) { *r.UTCOffset = "x" }},
		"end date":     {"endDate must be ISO date", func(r *request) { *r.EndDate = "x" }},
		"end time":     {"endTime must be 24-hour", func(r *request) { *r.EndTime = "x" }},
		"end offset":   {"endUTCOffset: must use", func(r *request) { *r.EndUTCOffset = "x" }},
		"location":     {"location must be valid UTF-8", func(r *request) { *r.Location = invalidUTF8 }},
		"description":  {"description must be valid UTF-8", func(r *request) { *r.Description = invalidUTF8 }},
		"duration":     {"durationMinutes must be between", func(r *request) { *r.DurationMinutes = -1 }},
		"participants": {"participants[1] \"c1\" is duplicated", func(r *request) { *r.Participants = []string{"c1", "c1"} }},
	})
	_, err := UpdateEventHappeningRequest{RequestID: "request1"}.Fingerprint("event1@other")
	assertRejected(t, err, "same-Space bare Happening ID")
	_, err = UpdateEventHappeningRequest{}.Fingerprint("event1")
	assertRejected(t, err, "requestID is required")
}

func TestHappeningPriceProjectionInvalidCases(t *testing.T) {
	type prices = WithHappeningPrices
	runInvalidCases(t, validHappeningPrices, prices.ValidateProjection, map[string]invalidCase[prices]{
		"count":           {"prices exceeds maximum item count 100", func(p *prices) { p.Prices = make([]*HappeningPrice, 101) }},
		"reserved ID":     {`prices[0]: id must not be "*"`, func(p *prices) { p.Prices[0].ID = "*" }},
		"ID encoding":     {"prices[0]: id must be valid UTF-8", func(p *prices) { p.Prices[0].ID = invalidUTF8 }},
		"no unit":         {"term: unit is required", func(p *prices) { p.Prices[0].Term.Unit = "" }},
		"unit":            {`term: unknown unit "fortnight"`, func(p *prices) { p.Prices[0].Term.Unit = "fortnight" }},
		"length":          {"term: length must be positive, got 0", func(p *prices) { p.Prices[0].Term.Length = 0 }},
		"currency":        {"amount: currency not provided", func(p *prices) { p.Prices[0].Amount.Currency = "" }},
		"negative amount": {"amount must be positive or zero", func(p *prices) { p.Prices[0].Amount.Value = -1 }},
		"negative count":  {"expenseQuantity must be positive or zero", func(p *prices) { p.Prices[0].ExpenseQuantity = -1 }},
		"unsafe length":   {"term.length exceeds maximum safe integer", func(p *prices) { p.Prices[0].Term.Length = math.MaxInt }},
		"unsafe amount":   {"amount.value exceeds maximum safe integer", func(p *prices) { p.Prices[0].Amount = money.Amount{Currency: "EUR", Value: math.MaxInt64} }},
		"unsafe count":    {"expenseQuantity exceeds maximum safe integer", func(p *prices) { p.Prices[0].ExpenseQuantity = math.MaxInt }},
		"duplicate ID":    {`prices[1].id duplicates "single1"`, func(p *prices) { p.Prices[1].ID = "single1" }},
	})
}

func TestTermString(t *testing.T) {
	for want, term := range map[string]Term{
		"single":   {Unit: TermUnitSingle, Length: 1},
		"1 month":  {Unit: TermUnitMonth, Length: 1},
		"3 months": {Unit: TermUnitMonth, Length: 3},
	} {
		if got := term.String(); got != want {
			t.Errorf("%+v.String() = %q, want %q", term, got, want)
		}
	}
}

// Two invalid extensions must always report the same one.
func TestRecurringExtensionErrorIsDeterministic(t *testing.T) {
	request := validRecurringRequest()
	request.Extensions = map[string]json.RawMessage{"b": json.RawMessage(`1`), "a": json.RawMessage(`1`), "c": json.RawMessage(`1`)}
	for range 20 {
		assertRejected(t, request.Validate(), "extensions[a]:")
	}
}
