package calendariusmodels

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

var (
	testResource = coretypes.ItemRef{ExtID: "contactus", Collection: "contacts", ItemID: "c_ana"}
	testHolder   = coretypes.ItemRef{ExtID: "commitius", Collection: "orders", ItemID: "o_ab12"}
)

func validSlotReservation() SlotReservation {
	return SlotReservation{
		StartsAt:  time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC),
		Minutes:   30,
		Resource:  testResource,
		Holder:    testHolder,
		RequestID: "r1",
	}
}

func newYorkForTest() *time.Location {
	newYork, _ := time.LoadLocation("America/New_York")
	return newYork
}

func dublinForTest() *time.Location {
	dublin, _ := time.LoadLocation("Europe/Dublin")
	return dublin
}

func TestSlotReservation_Validate(t *testing.T) {
	if err := validSlotReservation().Validate(); err != nil {
		t.Fatalf("valid reservation: %v", err)
	}
	for name, mutate := range map[string]func(*SlotReservation){
		"zero start":       func(v *SlotReservation) { v.StartsAt = time.Time{} },
		"seconds":          func(v *SlotReservation) { v.StartsAt = v.StartsAt.Add(time.Second) },
		"nanoseconds":      func(v *SlotReservation) { v.StartsAt = v.StartsAt.Add(time.Nanosecond) },
		"zero minutes":     func(v *SlotReservation) { v.Minutes = 0 },
		"too many minutes": func(v *SlotReservation) { v.Minutes = RecurringDurationMaxMinutes + 1 },
		"no resource":      func(v *SlotReservation) { v.Resource = coretypes.ItemRef{} },
		"not contactus":    func(v *SlotReservation) { v.Resource.ExtID = "assetus" },
		"not contacts":     func(v *SlotReservation) { v.Resource.Collection = "members" },
		"no contact ID":    func(v *SlotReservation) { v.Resource.ItemID = "" },
		"resource @space":  func(v *SlotReservation) { v.Resource.ItemID = "c_ana@ops" },
		"resource path":    func(v *SlotReservation) { v.Resource.ItemID = "c/ana" },
		"non-ASCII ID":     func(v *SlotReservation) { v.Resource.ItemID = "c_é" },
		"after year 9999": func(v *SlotReservation) {
			v.StartsAt = time.Date(9999, time.December, 31, 20, 0, 0, 0, newYorkForTest())
		},
		"ends after 9999":  func(v *SlotReservation) { v.StartsAt = time.Date(9999, time.December, 31, 23, 50, 0, 0, time.UTC) },
		"before year 0001": func(v *SlotReservation) { v.StartsAt = time.Date(0, time.December, 31, 23, 0, 0, 0, time.UTC) },
		"LMT seconds":      func(v *SlotReservation) { v.StartsAt = time.Date(1900, time.January, 1, 18, 0, 0, 0, dublinForTest()) },
		"LMT seconds, UTC": func(v *SlotReservation) {
			v.StartsAt = time.Date(1900, time.January, 1, 18, 0, 0, 0, dublinForTest()).UTC()
		},
		"resource subPath": func(v *SlotReservation) { v.Resource.SubPath = "/slots" },
		"long contact ID":  func(v *SlotReservation) { v.Resource.ItemID = strings.Repeat("c", SlotReservationRefPartMaxBytes+1) },
		"empty holder":     func(v *SlotReservation) { v.Holder = coretypes.ItemRef{} },
		"no holder module": func(v *SlotReservation) { v.Holder.ExtID = "" },
		"holder path":      func(v *SlotReservation) { v.Holder.Collection = "cm/sessions" },
		"holder @space":    func(v *SlotReservation) { v.Holder.ItemID = "o_ab12@ops" },
		"spaced holder":    func(v *SlotReservation) { v.Holder.ItemID = " o_ab12" },
		"long holder":      func(v *SlotReservation) { v.Holder.ItemID = strings.Repeat("h", SlotReservationRefPartMaxBytes+1) },
		"holder subPath":   func(v *SlotReservation) { v.Holder.SubPath = "x" },
		"holder colon":     func(v *SlotReservation) { v.Holder.Collection = "orders:x" },
		"holder tab":       func(v *SlotReservation) { v.Holder.ItemID = "o\tab" },
		"holder control":   func(v *SlotReservation) { v.Holder.ExtID = "commi\x00tius" },
		"holder bad UTF-8": func(v *SlotReservation) { v.Holder.ItemID = "o\xff" },
		"hyphen resource":  func(v *SlotReservation) { v.Resource.ItemID = "c-ana" },
		"no request ID":    func(v *SlotReservation) { v.RequestID = "" },
		"long request ID":  func(v *SlotReservation) { v.RequestID = strings.Repeat("r", SlotReservationRequestIDMaxBytes+1) },
	} {
		v := validSlotReservation()
		mutate(&v)
		if err := v.Validate(); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
		}
	}
}

// Holders may carry hyphens and other characters linkage refs use; every
// accepted holder is a valid coretypes.ItemRef.
func TestValidateSlotReservationHolder_Accepts(t *testing.T) {
	for _, holder := range []coretypes.ItemRef{
		{ExtID: "chess-raiders", Collection: "sessions", ItemID: "cm-personal-a1b2c3d4e5f60708"},
		{ExtID: "commitius", Collection: "cm-sessions", ItemID: "rs123.2026-10-22T17~00"},
		{ExtID: "commitius", Collection: "orders", ItemID: "zakaz-é"},
		{ExtID: "commitius", Collection: "orders", ItemID: strings.Repeat("h", SlotReservationRefPartMaxBytes)},
	} {
		if err := ValidateSlotReservationHolder(holder); err != nil {
			t.Errorf("ValidateSlotReservationHolder(%v) = %v", holder, err)
		}
		if err := holder.Validate(); err != nil {
			t.Errorf("%v is not a valid ItemRef: %v", holder, err)
		}
		v := validSlotReservation()
		v.Holder = holder
		if err := v.Validate(); err != nil {
			t.Errorf("Validate() with holder %v = %v", holder, err)
		}
	}
}

func TestSlotReservation_OverlapsAndInterval(t *testing.T) {
	base := validSlotReservation() // 10:00-10:30
	at := func(hour, minute, minutes int) SlotReservation {
		v := base
		v.StartsAt = time.Date(2026, time.December, 21, hour, minute, 0, 0, time.UTC)
		v.Minutes = minutes
		return v
	}
	if !base.End().Equal(at(10, 30, 1).StartsAt) {
		t.Fatalf("End() = %v", base.End())
	}
	for name, c := range map[string]struct {
		other SlotReservation
		want  bool
	}{
		"identical":       {at(10, 0, 30), true},
		"partial before":  {at(9, 45, 30), true},
		"partial after":   {at(10, 15, 30), true},
		"inside":          {at(10, 10, 5), true},
		"covering":        {at(9, 0, 120), true},
		"adjacent after":  {at(10, 30, 30), false},
		"adjacent before": {at(9, 30, 30), false},
		"apart":           {at(12, 0, 30), false},
	} {
		if got := base.Overlaps(c.other); got != c.want {
			t.Errorf("%s: Overlaps() = %v, want %v", name, got, c.want)
		}
		if got := c.other.Overlaps(base); got != c.want {
			t.Errorf("%s: symmetric Overlaps() = %v, want %v", name, got, c.want)
		}
	}
	other := at(10, 15, 30)
	other.Holder.ItemID = "other"
	if !base.Conflicts(other) || base.Conflicts(at(10, 15, 30)) {
		t.Fatal("Conflicts() must hold only for another holder")
	}
	other.Resource.ItemID = "c_bob"
	if base.Conflicts(other) {
		t.Fatal("Conflicts() must hold only for the same resource")
	}
	other.Resource.ItemID, other.StartsAt = base.Resource.ItemID, base.End()
	if base.Conflicts(other) {
		t.Fatal("Conflicts() must not hold for adjacent intervals")
	}
	if !base.SameInterval(at(10, 0, 30)) || base.SameInterval(at(10, 0, 15)) || base.SameInterval(at(10, 15, 30)) {
		t.Fatal("SameInterval() mismatch")
	}
	otherContact := at(10, 0, 30)
	otherContact.Resource.ItemID = "c_bob"
	if !base.SameHold(at(10, 0, 30)) || base.SameHold(otherContact) || base.SameHold(at(10, 0, 15)) {
		t.Fatal("SameHold() mismatch")
	}
}

func TestSlotReservation_ValidateLocalDay(t *testing.T) {
	dublin, _ := time.LoadLocation("Europe/Dublin")
	at := func(month time.Month, day, hour, minute, minutes int) SlotReservation {
		v := validSlotReservation()
		v.StartsAt = time.Date(2026, month, day, hour, minute, 0, 0, dublin)
		v.Minutes = minutes
		return v
	}
	valid := map[string]SlotReservation{
		"inside the day":          at(time.December, 21, 10, 0, 30),
		"starts at midnight":      at(time.December, 21, 0, 0, 30),
		"ends at next midnight":   at(time.December, 21, 23, 30, 30),
		"long day before DST end": at(time.October, 25, 23, 0, 60),
	}
	for name, v := range valid {
		date := v.StartsAt.In(dublin).Format(time.DateOnly)
		if err := v.ValidateLocalDay(date, dublin); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	invalid := map[string]struct {
		v    SlotReservation
		date string
	}{
		"crosses midnight":   {at(time.December, 21, 23, 50, 20), "2026-12-21"},
		"other local date":   {at(time.December, 22, 10, 0, 30), "2026-12-21"},
		"UTC date not local": {at(time.October, 22, 0, 30, 30), "2026-10-21"}, // 23:30Z on the 21st
		"bad date":           {at(time.December, 21, 10, 0, 30), "21-12-2026"},
	}
	// America/St_Johns fell back at 00:01 NDT on 2009-11-01 to 23:01 NST on
	// 2009-10-31: 02:30Z (00:00 NDT on the 1st) for 30 minutes ends at 23:30
	// on the 31st.
	stJohns, _ := time.LoadLocation("America/St_Johns")
	rollback := validSlotReservation()
	rollback.StartsAt = time.Date(2009, time.November, 1, 2, 30, 0, 0, time.UTC)
	if err := rollback.ValidateLocalDay("2009-11-01", stJohns); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("clock rollback: error = %v, want ErrInvalidRecurringRequest", err)
	}
	// 23:50 NDT on 2009-10-31 (02:20Z) for 20 minutes passes midnight and,
	// after the fall-back, ends at 23:10 NST on the 31st again.
	forwardAndBack := validSlotReservation()
	forwardAndBack.StartsAt = time.Date(2009, time.November, 1, 2, 20, 0, 0, time.UTC)
	forwardAndBack.Minutes = 20
	if err := forwardAndBack.ValidateLocalDay("2009-10-31", stJohns); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("midnight passed before a rollback: error = %v, want ErrInvalidRecurringRequest", err)
	}
	// 75 minutes from 02:30Z: 00:00-00:01 NDT on the 1st, then 23:01-23:59
	// NST on the 31st, then 00:00-00:15 NST on the 1st again. It starts and
	// ends on the 1st but spends 59 minutes on the 31st.
	outAndBack := validSlotReservation()
	outAndBack.StartsAt = time.Date(2009, time.November, 1, 2, 30, 0, 0, time.UTC)
	outAndBack.Minutes = 75
	if got := outAndBack.End().Add(-time.Nanosecond).In(stJohns).Format(time.DateOnly); got != "2009-11-01" {
		t.Fatalf("fixture: the last instant is on %s, want back on 2009-11-01", got)
	}
	if err := outAndBack.ValidateLocalDay("2009-11-01", stJohns); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("leaves the local date and comes back: error = %v, want ErrInvalidRecurringRequest", err)
	}
	// In UTC (no zone periods) a whole day is fine.
	utcDay := validSlotReservation()
	utcDay.StartsAt, utcDay.Minutes = time.Date(2026, time.December, 21, 0, 0, 0, 0, time.UTC), RecurringDurationMaxMinutes
	if err := utcDay.ValidateLocalDay("2026-12-21", time.UTC); err != nil {
		t.Errorf("whole UTC day: %v", err)
	}
	if err := utcDay.ValidateLocalDay("0000-12-31", time.UTC); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("year 0: error = %v, want ErrInvalidRecurringRequest", err)
	}
	// The interval is checked on its own: an empty or too long one is never
	// on a date.
	for _, minutes := range []int{0, -5, RecurringDurationMaxMinutes + 1} {
		empty := utcDay
		empty.Minutes = minutes
		if err := empty.ValidateLocalDay("2026-12-21", time.UTC); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%d minutes: error = %v, want ErrInvalidRecurringRequest", minutes, err)
		}
	}
	if err := (SlotReservation{}).ValidateLocalDay("2026-12-21", time.UTC); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("zero reservation: error = %v, want ErrInvalidRecurringRequest", err)
	}
	if err := (SlotReservation{Minutes: 30}).ValidateLocalDay("0001-01-01", time.UTC); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("zero StartsAt on 0001-01-01: error = %v, want ErrInvalidRecurringRequest", err)
	}
	// An overnight slot's part after local midnight is not on its date.
	overnight := validSlotReservation()
	overnight.StartsAt, overnight.Minutes = time.Date(2026, time.December, 21, 23, 45, 0, 0, time.UTC), 30
	if err := overnight.ValidateLocalDay("2026-12-21", time.UTC); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("past midnight: error = %v, want ErrInvalidRecurringRequest", err)
	}
	for name, c := range invalid {
		if err := c.v.ValidateLocalDay(c.date, dublin); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
		}
	}
}

func TestCompareSlotReservations(t *testing.T) {
	a := validSlotReservation()
	later, otherHolder, otherRequest := a, a, a
	later.StartsAt = a.StartsAt.Add(time.Minute)
	otherHolder.Holder.ItemID = a.Holder.ItemID + "z"
	otherRequest.RequestID = a.RequestID + "z"
	for name, c := range map[string]struct {
		x, y SlotReservation
		want int
	}{
		"equal":                  {a, a, 0},
		"earlier first":          {a, later, -1},
		"later last":             {later, a, 1},
		"by holder":              {a, otherHolder, -1},
		"by request ID":          {a, otherRequest, -1},
		"holder over request ID": {otherHolder, otherRequest, 1},
	} {
		if got := CompareSlotReservations(c.x, c.y); got != c.want {
			t.Errorf("%s: CompareSlotReservations() = %d, want %d", name, got, c.want)
		}
	}
}

// Go before 1.27.5 reports 2040-12-31T00:00Z as the end of New York's
// 2040 winter period, which is before 01:00Z: the walk must still end.
func TestSlotReservation_ValidateLocalDay_ZoneBoundsWithoutProgress(t *testing.T) {
	newYork, _ := time.LoadLocation("America/New_York")
	v := validSlotReservation()
	v.StartsAt = time.Date(2040, time.December, 31, 1, 0, 0, 0, time.UTC) // 20:00 EST on the 30th
	if err := v.ValidateLocalDay("2040-12-30", newYork); err != nil {
		t.Fatalf("2040-12-31T01:00Z in New York: %v", err)
	}

	stuck := zoneBounds
	defer func() { zoneBounds = stuck }()
	zoneBounds = func(t time.Time) (time.Time, time.Time) { return t.Add(-time.Hour), t } // never moves forward
	if err := v.ValidateLocalDay("2040-12-30", newYork); err != nil {
		t.Errorf("stuck bounds, valid interval: %v", err)
	}
	stJohns, _ := time.LoadLocation("America/St_Johns")
	outAndBack := validSlotReservation()
	outAndBack.StartsAt = time.Date(2009, time.November, 1, 2, 30, 0, 0, time.UTC)
	outAndBack.Minutes = 75
	if err := outAndBack.ValidateLocalDay("2009-11-01", stJohns); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Errorf("stuck bounds, leaves the local date: error = %v, want ErrInvalidRecurringRequest", err)
	}
}

func TestSlotReservation_ValidateLocalDay_StepBudget(t *testing.T) {
	stuck := zoneBounds
	defer func() { zoneBounds = stuck }()
	day := validSlotReservation()
	day.StartsAt, day.Minutes = time.Date(2026, time.December, 21, 0, 0, 0, 0, time.UTC), RecurringDurationMaxMinutes

	// One second forward, then stuck: 1441 steps for 1440 minutes, within
	// the budget.
	calls := 0
	zoneBounds = func(t time.Time) (time.Time, time.Time) {
		if calls++; calls == 1 {
			return t, t.Add(time.Second)
		}
		return t, t
	}
	if err := day.ValidateLocalDay("2026-12-21", time.UTC); err != nil {
		t.Fatalf("one second, then stuck: %v", err)
	}
	// One nanosecond forward every time: the budget runs out.
	zoneBounds = func(t time.Time) (time.Time, time.Time) { return t, t.Add(time.Nanosecond) }
	if err := day.ValidateLocalDay("2026-12-21", time.UTC); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Fatalf("crawling bounds: error = %v, want ErrInvalidRecurringRequest", err)
	}
}

func TestSlotReservation_ValidateLocalDay_NilLocation(t *testing.T) {
	if err := validSlotReservation().ValidateLocalDay("2026-12-21", nil); !errors.Is(err, ErrInvalidRecurringRequest) {
		t.Fatalf("nil location: error = %v, want ErrInvalidRecurringRequest", err)
	}
}

func TestSlotReservation_ValidateLimits(t *testing.T) {
	v := validSlotReservation()
	v.Resource.ItemID = strings.Repeat("c", SlotReservationRefPartMaxBytes)
	v.Holder = coretypes.ItemRef{
		ExtID:      coretypes.ExtID(strings.Repeat("m", SlotReservationRefPartMaxBytes)),
		Collection: strings.Repeat("c", SlotReservationRefPartMaxBytes),
		ItemID:     strings.Repeat("i", SlotReservationRefPartMaxBytes),
	}
	v.RequestID = strings.Repeat("r", SlotReservationRequestIDMaxBytes)
	if err := v.Validate(); err != nil {
		t.Fatalf("reservation at the limits: %v", err)
	}
}

func TestSlotReservationConflict(t *testing.T) {
	at := func(minute, minutes int, holder, contact string) SlotReservation {
		v := validSlotReservation()
		v.StartsAt = v.StartsAt.Add(time.Duration(minute) * time.Minute)
		v.Minutes = minutes
		v.Holder.ItemID = holder
		v.Resource.ItemID = contact
		return v
	}
	for name, c := range map[string]struct {
		reservations []SlotReservation
		want         bool
	}{
		"none":                       {nil, false},
		"one":                        {[]SlotReservation{at(0, 30, "a", "c_ana")}, false},
		"holder overlaps itself":     {[]SlotReservation{at(0, 30, "a", "c_ana"), at(10, 30, "a", "c_ana"), at(0, 90, "a", "c_ana")}, false},
		"adjacent holders":           {[]SlotReservation{at(30, 30, "b", "c_ana"), at(0, 30, "a", "c_ana"), at(60, 10, "a", "c_ana")}, false},
		"other resources":            {[]SlotReservation{at(0, 30, "a", "c_ana"), at(0, 30, "b", "c_bob")}, false},
		"same start":                 {[]SlotReservation{at(0, 30, "a", "c_ana"), at(0, 30, "b", "c_ana")}, true},
		"inside a long hold":         {[]SlotReservation{at(0, 120, "a", "c_ana"), at(10, 5, "a", "c_ana"), at(60, 5, "b", "c_ana")}, true},
		"other holder behind latest": {[]SlotReservation{at(0, 60, "b", "c_ana"), at(5, 120, "a", "c_ana"), at(30, 5, "a", "c_ana")}, true},
		"second latest of three":     {[]SlotReservation{at(0, 50, "b", "c_ana"), at(1, 100, "a", "c_ana"), at(2, 10, "c", "c_ana"), at(40, 5, "a", "c_ana")}, true},
		"other holder ended":         {[]SlotReservation{at(0, 10, "b", "c_ana"), at(5, 120, "a", "c_ana"), at(30, 5, "a", "c_ana")}, true},
		"other holder ended before":  {[]SlotReservation{at(0, 10, "b", "c_ana"), at(10, 120, "a", "c_ana"), at(30, 5, "a", "c_ana")}, false},
	} {
		x, y, found := SlotReservationConflict(slices.Clone(c.reservations))
		if found != c.want || found && !x.Conflicts(y) {
			t.Errorf("%s: SlotReservationConflict() = (%v, %v, %v), want %v", name, x, y, found, c.want)
		}
		// The pairwise definition agrees.
		pairwise := false
		for i := range c.reservations {
			for j := range i {
				pairwise = pairwise || c.reservations[i].Conflicts(c.reservations[j])
			}
		}
		if pairwise != c.want {
			t.Errorf("%s: pairwise = %v, want %v", name, pairwise, c.want)
		}
	}
}

func TestCompareItemRefs(t *testing.T) {
	a := testHolder
	for name, c := range map[string]struct {
		mutate func(*coretypes.ItemRef)
		want   int
	}{
		"equal":      {func(*coretypes.ItemRef) {}, 0},
		"module":     {func(r *coretypes.ItemRef) { r.ExtID = "a" }, 1},
		"collection": {func(r *coretypes.ItemRef) { r.Collection = "z" }, -1},
		"itemID":     {func(r *coretypes.ItemRef) { r.ItemID = "zz" }, -1},
		"subPath":    {func(r *coretypes.ItemRef) { r.SubPath = "x" }, -1},
	} {
		b := a
		c.mutate(&b)
		if got := CompareItemRefs(a, b); got != c.want {
			t.Errorf("%s: CompareItemRefs() = %d, want %d", name, got, c.want)
		}
	}
}

func TestSlotReservationQuery(t *testing.T) {
	from := time.Date(2026, time.October, 22, 0, 0, 0, 0, time.UTC)
	valid := SlotReservationQuery{From: from, To: from.Add(SlotReservationListMaxRange)}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid query: %v", err)
	}
	filtered := valid
	filtered.Resource, filtered.HappeningID = testResource, "h1"
	if err := filtered.Validate(); err != nil {
		t.Fatalf("filtered query: %v", err)
	}
	for name, mutate := range map[string]func(*SlotReservationQuery){
		"empty range": func(q *SlotReservationQuery) { q.To = q.From },
		"too long":    func(q *SlotReservationQuery) { q.To = q.To.Add(time.Minute) },
		"before 0001": func(q *SlotReservationQuery) {
			q.From, q.To = time.Date(0, 12, 31, 0, 0, 0, 0, time.UTC), from.AddDate(-2026, 0, 0)
		},
		"after 9999": func(q *SlotReservationQuery) {
			q.From, q.To = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(10000, 1, 1, 0, 0, 1, 0, time.UTC)
		},
		"bad resource":    func(q *SlotReservationQuery) { q.Resource = testHolder },
		"bad happeningID": func(q *SlotReservationQuery) { q.HappeningID = "a/b" },
	} {
		q := valid
		mutate(&q)
		if err := q.Validate(); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
		}
	}
	r := validSlotReservation() // 2026-12-21 10:00-10:30Z
	q := SlotReservationQuery{From: r.StartsAt.Add(29 * time.Minute), To: r.StartsAt.Add(time.Hour)}
	if !q.Matches("h1", r) {
		t.Fatal("an overlapping reservation must match")
	}
	for name, q := range map[string]SlotReservationQuery{
		"ends at From":    {From: r.End(), To: r.End().Add(time.Hour)},
		"starts at To":    {From: r.StartsAt.Add(-time.Hour), To: r.StartsAt},
		"other resource":  {From: q.From, To: q.To, Resource: coretypes.ItemRef{ExtID: "contactus", Collection: "contacts", ItemID: "c_bob"}},
		"other happening": {From: q.From, To: q.To, HappeningID: "h2"},
	} {
		if q.Matches("h1", r) {
			t.Errorf("%s: must not match", name)
		}
	}
}

func TestCompareOccurrenceSlotReservations(t *testing.T) {
	a := OccurrenceSlotReservation{HappeningID: "h1", SlotID: "0", LocalDate: "2026-12-21", Reservation: validSlotReservation()}
	for name, c := range map[string]struct {
		mutate func(*OccurrenceSlotReservation)
		want   int
	}{
		"equal":      {func(*OccurrenceSlotReservation) {}, 0},
		"later":      {func(o *OccurrenceSlotReservation) { o.Reservation.StartsAt = o.Reservation.StartsAt.Add(time.Minute) }, -1},
		"happening":  {func(o *OccurrenceSlotReservation) { o.HappeningID = "h0" }, 1},
		"slot":       {func(o *OccurrenceSlotReservation) { o.SlotID = "1" }, -1},
		"local date": {func(o *OccurrenceSlotReservation) { o.LocalDate = "2026-12-22" }, -1},
		"request":    {func(o *OccurrenceSlotReservation) { o.Reservation.RequestID = "r2" }, -1},
	} {
		b := a
		c.mutate(&b)
		if got := CompareOccurrenceSlotReservations(a, b); got != c.want {
			t.Errorf("%s: CompareOccurrenceSlotReservations() = %d, want %d", name, got, c.want)
		}
	}
}

func TestValidateRecurringSpaceAndHappeningIDs(t *testing.T) {
	if err := ValidateRecurringSpaceID("space1"); err != nil {
		t.Fatalf("valid space ID: %v", err)
	}
	for _, id := range []string{"h1", "_h_", "___", "h.1", "x__", strings.Repeat("h", RecurringHappeningIDMaxBytes)} {
		if err := ValidateRecurringHappeningID(id); err != nil {
			t.Errorf("valid happening ID %q: %v", id, err)
		}
	}
	for _, err := range []error{
		ValidateRecurringSpaceID(""), ValidateRecurringSpaceID("bad-space"),
		ValidateRecurringHappeningID(""), ValidateRecurringHappeningID(" h1"), ValidateRecurringHappeningID("h/1"),
		ValidateRecurringHappeningID("."), ValidateRecurringHappeningID(".."), ValidateRecurringHappeningID("__x__"),
		ValidateRecurringHappeningID("____"), ValidateRecurringHappeningID("h\xff"), ValidateRecurringHappeningID("h\x00"),
		ValidateRecurringHappeningID(strings.Repeat("h", RecurringHappeningIDMaxBytes+1)),
	} {
		if !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("error = %v, want ErrInvalidRecurringRequest", err)
		}
	}
}

// SlotReservationConflict agrees with the pairwise definition on random sets.
func TestSlotReservationConflict_MatchesPairwise(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		reservations := make([]SlotReservation, 1+random.IntN(8))
		for i := range reservations {
			v := validSlotReservation()
			v.StartsAt = v.StartsAt.Add(time.Duration(random.IntN(120)) * time.Minute)
			v.Minutes = random.IntN(61) - 1 // includes empty intervals, which conflict with nothing
			v.Holder.ItemID = string(rune('a' + random.IntN(3)))
			v.Resource.ItemID = []string{"c_ana", "c_bob"}[random.IntN(2)]
			reservations[i] = v
		}
		pairwise := false
		for i := range reservations {
			for j := range i {
				pairwise = pairwise || reservations[i].Conflicts(reservations[j])
			}
		}
		if _, _, found := SlotReservationConflict(slices.Clone(reservations)); found != pairwise {
			t.Fatalf("SlotReservationConflict() = %v, pairwise %v for %+v", found, pairwise, reservations)
		}
	}
}

func TestSlotReservation_Lease(t *testing.T) {
	at := time.Date(2026, time.October, 22, 17, 0, 0, 0, time.UTC)
	confirmed := SlotReservation{}
	lease := SlotReservation{ExpiresAt: at}
	if !confirmed.Confirmed() || !confirmed.LiveAt(at.Add(1000*time.Hour)) {
		t.Fatal("a confirmed hold is live forever")
	}
	if lease.Confirmed() || !lease.LiveAt(at.Add(-time.Nanosecond)) || lease.LiveAt(at) || lease.LiveAt(at.Add(time.Minute)) {
		t.Fatal("a lease is live before ExpiresAt only")
	}
	if !lease.SameHold(confirmed) || !(SlotReservation{LeaseID: "a"}).SameHold(SlotReservation{LeaseID: "b"}) {
		t.Fatal("SameHold ignores ExpiresAt and LeaseID")
	}
	dublin, err := time.LoadLocation("Europe/Dublin")
	if err != nil {
		t.Fatal(err)
	}
	got := SlotReservationExpiresAt(time.Date(2026, time.October, 22, 18, 0, 0, 123456789, dublin), 30*time.Minute)
	if want := time.Date(2026, time.October, 22, 17, 30, 0, 123456000, time.UTC); !got.Equal(want) || got.Location() != time.UTC {
		t.Fatalf("SlotReservationExpiresAt() = %v, want %v", got, want)
	}
	for _, hold := range []time.Duration{SlotReservationHoldMin, 30 * time.Minute, SlotReservationHoldMax} {
		if err := ValidateSlotReservationHold(hold); err != nil {
			t.Errorf("hold %s: %v", hold, err)
		}
	}
	for _, hold := range []time.Duration{0, -time.Minute, SlotReservationHoldMin - time.Nanosecond, SlotReservationHoldMax + time.Nanosecond} {
		if err := ValidateSlotReservationHold(hold); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("hold %s: error = %v", hold, err)
		}
	}
}

func TestValidateSlotReservationLeaseID(t *testing.T) {
	for _, leaseID := range []string{"a", "KZ3N7Q2X5V4RWHJ6PA0TCMDB8E", "lease-1_x", strings.Repeat("z", SlotReservationLeaseIDMaxBytes)} {
		if err := ValidateSlotReservationLeaseID(leaseID); err != nil {
			t.Errorf("%q: %v", leaseID, err)
		}
	}
	for _, leaseID := range []string{"", " a", "a b", "a/b", "a.b", "é", "a\x00", strings.Repeat("z", SlotReservationLeaseIDMaxBytes+1)} {
		if err := ValidateSlotReservationLeaseID(leaseID); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%q: error = %v", leaseID, err)
		}
	}
}
