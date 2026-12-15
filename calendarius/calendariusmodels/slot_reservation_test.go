package calendariusmodels

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func validSlotReservation() SlotReservation {
	return SlotReservation{
		StartsAt:  time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC),
		Minutes:   30,
		Holder:    "cmSessions/ab12",
		RequestID: "r1",
	}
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
		"empty holder":     func(v *SlotReservation) { v.Holder = "" },
		"spaced holder":    func(v *SlotReservation) { v.Holder = " h" },
		"long holder":      func(v *SlotReservation) { v.Holder = strings.Repeat("h", SlotReservationHolderMaxBytes+1) },
		"no request ID":    func(v *SlotReservation) { v.RequestID = "" },
	} {
		v := validSlotReservation()
		mutate(&v)
		if err := v.Validate(); !errors.Is(err, ErrInvalidRecurringRequest) {
			t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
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
	if !base.SameInterval(at(10, 0, 30)) || base.SameInterval(at(10, 0, 15)) || base.SameInterval(at(10, 15, 30)) {
		t.Fatal("SameInterval() mismatch")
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
	otherHolder.Holder = a.Holder + "z"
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
