package facade4calendariustest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ConformanceReservationResource is the contact the conformance reservations
// hold, in RecurringScheduleConformanceSpaceID.
var ConformanceReservationResource = coretypes.ItemRef{ExtID: "contactus", Collection: "contacts", ItemID: "c_ana"}

// ConformanceReservationContactIDs are the active contacts, and
// ConformanceDeletedContactID the contact with status "deleted", that
// newFacade must seed in RecurringScheduleConformanceSpaceID. Any other
// contact ID is missing.
var ConformanceReservationContactIDs = []string{"c_ana", "c_bob"}

// ConformanceDeletedContactID is a contact whose record has status "deleted".
const ConformanceDeletedContactID = "c_gone"

// ConformanceSecondSpaceID is a second Space of which
// RecurringScheduleConformanceUserID is a member, seeded with the same
// ConformanceReservationContactIDs contacts: the suite checks that one
// Space's reservations neither block nor list in the other.
const ConformanceSecondSpaceID = "space2"

// ConformanceReservationHolder is the holder the conformance reservations
// use, a neutral linkage reference: {commitius, orders, itemID}.
func ConformanceReservationHolder(itemID string) coretypes.ItemRef {
	return coretypes.ItemRef{ExtID: "commitius", Collection: "orders", ItemID: itemID}
}

// SlotReservationsConformanceFacade is what the reservation suite drives: the
// recurring schedule (to create and change occurrences), the reservations and
// two test hooks.
type SlotReservationsConformanceFacade interface {
	facade4calendarius.RecurringScheduleFacade
	facade4calendarius.SlotReservationsFacade
	// DeleteHappeningRecord is a test hook: it removes the Happening's own
	// record from spaceID as an out-of-band delete would, and leaves the
	// reservations stored on day records as they are.
	DeleteHappeningRecord(ctx context.Context, spaceID, happeningID string) error
	// AdvanceClock is a test hook: it moves the provider's clock, which
	// stands still otherwise, forward by d.
	AdvanceClock(d time.Duration)
}

// ConformanceReservationHold is the lease the conformance reservations take.
const ConformanceReservationHold = 30 * time.Minute

// RunSlotReservationsFacadeConformance verifies the portable behaviour of a
// SlotReservationsFacade. newFacade must return a fresh implementation for
// each subtest, with the RecurringScheduleFacade fixtures, the
// ConformanceReservationContactIDs contacts and the deleted
// ConformanceDeletedContactID contact seeded, ConformanceSecondSpaceID
// seeded with the same member and active contacts, and the
// DeleteHappeningRecord and AdvanceClock test hooks.
func RunSlotReservationsFacadeConformance(
	t *testing.T,
	newFacade func(t *testing.T) SlotReservationsConformanceFacade,
) {
	t.Helper()
	ctx := context.Background()
	const user, space, date = RecurringScheduleConformanceUserID, RecurringScheduleConformanceSpaceID, "2026-10-22"
	dublin, _ := time.LoadLocation("Europe/Dublin")
	holder := ConformanceReservationHolder

	create := func(t *testing.T, facade SlotReservationsConformanceFacade, request calendariusmodels.CreateRecurringHappeningRequest) string {
		t.Helper()
		created, err := facade.CreateRecurringHappening(ctx, user, space, request)
		if err != nil {
			t.Fatalf("CreateRecurringHappening(%s) error = %v", request.RequestID, err)
		}
		return created.HappeningID
	}
	// reservation is on Thursday 2026-10-22 in Dublin (IST, UTC+1).
	reservation := func(hour, minute, minutes int, holderID, requestID string) calendariusmodels.SlotReservation {
		return calendariusmodels.SlotReservation{
			StartsAt: time.Date(2026, time.October, 22, hour, minute, 0, 0, dublin),
			Minutes:  minutes, Resource: ConformanceReservationResource, Holder: holder(holderID), RequestID: requestID,
		}
	}
	otherResource := func(r calendariusmodels.SlotReservation) calendariusmodels.SlotReservation {
		r.Resource.ItemID = "c_bob"
		return r
	}
	const hold = ConformanceReservationHold
	reserve := func(facade SlotReservationsConformanceFacade, happeningID string, r calendariusmodels.SlotReservation) (calendariusmodels.SlotReservationDisposition, error) {
		result, err := facade.ReserveSlot(ctx, user, space, happeningID, "0", date, r, hold)
		return result.Disposition, err
	}
	mustReserve := func(t *testing.T, facade SlotReservationsConformanceFacade, happeningID string, r calendariusmodels.SlotReservation, want calendariusmodels.SlotReservationDisposition) calendariusmodels.SlotReservation {
		t.Helper()
		result, err := facade.ReserveSlot(ctx, user, space, happeningID, "0", date, r, hold)
		if err != nil || result.Disposition != want {
			t.Fatalf("ReserveSlot(%s/%s) = (%+v, %v), want %q", r.Holder.ItemID, r.RequestID, result, err, want)
		}
		if got := result.Reservation; !got.SameHold(r) || got.Holder != r.Holder || got.RequestID != r.RequestID || got.StartsAt.Location() != time.UTC {
			t.Fatalf("ReserveSlot(%s/%s) returned %+v", r.Holder.ItemID, r.RequestID, got)
		}
		return result.Reservation
	}
	confirm := func(facade SlotReservationsConformanceFacade, happeningID string, h coretypes.ItemRef, requestID string) (calendariusmodels.SlotReservationMutation, error) {
		return facade.ConfirmSlotReservation(ctx, user, space, happeningID, "0", date, h, requestID)
	}
	mustConfirm := func(t *testing.T, facade SlotReservationsConformanceFacade, happeningID string, r calendariusmodels.SlotReservation, want calendariusmodels.SlotReservationDisposition) {
		t.Helper()
		result, err := confirm(facade, happeningID, r.Holder, r.RequestID)
		if err != nil || result.Disposition != want || !result.Reservation.Confirmed() || !result.Reservation.SameHold(r) {
			t.Fatalf("ConfirmSlotReservation(%s/%s) = (%+v, %v), want %q", r.Holder.ItemID, r.RequestID, result, err, want)
		}
	}
	mustNotConfirm := func(t *testing.T, facade SlotReservationsConformanceFacade, happeningID string, r calendariusmodels.SlotReservation) {
		t.Helper()
		if result, err := confirm(facade, happeningID, r.Holder, r.RequestID); !errors.Is(err, facade4calendarius.ErrSlotReservationExpired) ||
			result != (calendariusmodels.SlotReservationMutation{}) {
			t.Fatalf("ConfirmSlotReservation(%s/%s) = (%+v, %v), want ErrSlotReservationExpired", r.Holder.ItemID, r.RequestID, result, err)
		}
	}
	mustRelease := func(t *testing.T, facade SlotReservationsConformanceFacade, happeningID string, h coretypes.ItemRef, requestID string, want calendariusmodels.SlotReleaseDisposition) {
		t.Helper()
		if result, err := facade.ReleaseSlotReservation(ctx, user, space, happeningID, "0", date, h, requestID); err != nil || result.Disposition != want {
			t.Fatalf("ReleaseSlotReservation(%s/%s) = (%+v, %v), want %q", h.ItemID, requestID, result, err, want)
		}
	}
	// list lists the reservations of 2026-10-20 .. 2026-10-26 (UTC).
	list := func(t *testing.T, facade SlotReservationsConformanceFacade, query calendariusmodels.SlotReservationQuery) []calendariusmodels.OccurrenceSlotReservation {
		t.Helper()
		if query.From.IsZero() {
			query.From = time.Date(2026, time.October, 20, 0, 0, 0, 0, time.UTC)
			query.To = query.From.AddDate(0, 0, 7)
		}
		got, err := facade.ListSlotReservations(ctx, space, query)
		if err != nil {
			t.Fatalf("ListSlotReservations() error = %v", err)
		}
		return got
	}
	requestIDs := func(listed []calendariusmodels.OccurrenceSlotReservation) (ids []string) {
		for _, l := range listed {
			ids = append(ids, l.Reservation.RequestID)
		}
		return ids
	}

	t.Run("ReserveSlotDispositionsAndOverlaps", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-reserve"))
		a1 := reservation(18, 0, 30, "a", "a1")
		leased := mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationAcquired)
		if leased.Confirmed() {
			t.Fatalf("a new hold is a lease: %+v", leased)
		}
		// A replay returns the same lease and does not extend it.
		facade.AdvanceClock(10 * time.Minute)
		if replayed := mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationReplayed); !replayed.ExpiresAt.Equal(leased.ExpiresAt) {
			t.Fatalf("replay moved ExpiresAt from %v to %v", leased.ExpiresAt, replayed.ExpiresAt)
		}
		nextDay := reservation(18, 0, 30, "b", "b1")
		nextDay.StartsAt = nextDay.StartsAt.AddDate(0, 0, 1)
		withSeconds := reservation(19, 0, 30, "b", "b1")
		withSeconds.StartsAt = withSeconds.StartsAt.Add(time.Second)
		noResource := reservation(19, 0, 30, "b", "b1")
		noResource.Resource.ItemID = ""
		unknownContact := reservation(19, 0, 30, "b", "b1")
		unknownContact.Resource.ItemID = "c_nobody"
		deletedContact := reservation(19, 0, 30, "b", "b1")
		deletedContact.Resource.ItemID = ConformanceDeletedContactID
		noHolder := reservation(19, 0, 30, "b", "b1")
		noHolder.Holder = coretypes.ItemRef{}
		for name, c := range map[string]struct {
			r    calendariusmodels.SlotReservation
			want error
		}{
			"identical interval":          {reservation(18, 0, 30, "b", "b1"), facade4calendarius.ErrSlotTaken},
			"partial overlap":             {reservation(18, 15, 30, "b", "b1"), facade4calendarius.ErrSlotTaken},
			"covering":                    {reservation(17, 0, 120, "b", "b1"), facade4calendarius.ErrSlotTaken},
			"same request, new interval":  {reservation(18, 0, 45, "a", "a1"), facade4calendarius.ErrRequestIDConflict},
			"same request, new resource":  {otherResource(reservation(18, 0, 30, "a", "a1")), facade4calendarius.ErrRequestIDConflict},
			"unknown contact":             {unknownContact, calendariusmodels.ErrInvalidRecurringRequest},
			"deleted contact":             {deletedContact, calendariusmodels.ErrInvalidRecurringRequest},
			"crosses midnight":            {reservation(23, 50, 20, "b", "b1"), calendariusmodels.ErrInvalidRecurringRequest},
			"starts on another local day": {nextDay, calendariusmodels.ErrInvalidRecurringRequest},
			"seconds":                     {withSeconds, calendariusmodels.ErrInvalidRecurringRequest},
			"no holder":                   {noHolder, calendariusmodels.ErrInvalidRecurringRequest},
			"no resource":                 {noResource, calendariusmodels.ErrInvalidRecurringRequest},
		} {
			if got, err := reserve(facade, id, c.r); !errors.Is(err, c.want) || got != "" {
				t.Errorf("%s: (%q, %v), want error %v", name, got, err, c.want)
			}
		}
		// Adjacent intervals do not overlap, the holder may overlap itself, an
		// end at exactly the next local midnight is on the day, and another
		// resource is not blocked.
		for _, r := range []calendariusmodels.SlotReservation{
			reservation(18, 30, 30, "b", "b1"), reservation(18, 0, 15, "a", "a2"),
			reservation(23, 30, 30, "c", "c1"), otherResource(reservation(18, 0, 30, "d", "d1")),
		} {
			mustReserve(t, facade, id, r, calendariusmodels.SlotReservationAcquired)
		}
		got := list(t, facade, calendariusmodels.SlotReservationQuery{})
		if fmt.Sprint(requestIDs(got)) != "[a1 a2 d1 b1 c1]" {
			t.Fatalf("listed = %+v", got)
		}
		if first := got[0]; first.HappeningID != id || first.SlotID != "0" || first.LocalDate != date ||
			!first.Reservation.StartsAt.Equal(a1.StartsAt) || first.Reservation.Minutes != 30 ||
			first.Reservation.Holder != a1.Holder || first.Reservation.Resource != ConformanceReservationResource ||
			!first.Reservation.ExpiresAt.Equal(leased.ExpiresAt) {
			t.Fatalf("first listed = %+v", first)
		}
	})

	t.Run("HoldersAreLinkageRefs", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-holders"))
		mine := reservation(18, 0, 30, "s1", "r1")
		mustReserve(t, facade, id, mine, calendariusmodels.SlotReservationAcquired)
		// The same item ID and collection under another module is another
		// holder: it is blocked, so two products never share a holder.
		for name, change := range map[string]func(*coretypes.ItemRef){
			"other module":     func(h *coretypes.ItemRef) { h.ExtID = "togethered" },
			"other collection": func(h *coretypes.ItemRef) { h.Collection = "cmBookings" },
			"other item":       func(h *coretypes.ItemRef) { h.ItemID = "s2" },
		} {
			theirs := mine
			change(&theirs.Holder)
			if got, err := reserve(facade, id, theirs); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
				t.Errorf("%s: error = %v, want ErrSlotTaken", name, err)
			}
		}
		again := mine
		again.RequestID = "r2"
		mustReserve(t, facade, id, again, calendariusmodels.SlotReservationAcquired)

		// Holder parts may carry hyphens, as Sneat extension and record IDs
		// do; the whole lifecycle works for such a holder.
		hyphenated := reservation(19, 0, 30, "x", "r1")
		hyphenated.Holder = coretypes.ItemRef{ExtID: "chess-raiders", Collection: "sessions", ItemID: "cm-personal-a1b2c3d4e5f60708"}
		mustReserve(t, facade, id, hyphenated, calendariusmodels.SlotReservationAcquired)
		mustReserve(t, facade, id, hyphenated, calendariusmodels.SlotReservationReplayed)
		mustConfirm(t, facade, id, hyphenated, calendariusmodels.SlotReservationConfirmed)
		mustRelease(t, facade, id, hyphenated.Holder, hyphenated.RequestID, calendariusmodels.SlotReleaseRemoved)
	})

	t.Run("RetryAfterTheHappeningClosedStillAnswers", func(t *testing.T) {
		for name, c := range map[string]struct {
			close  func(facade SlotReservationsConformanceFacade, id string) error
			newErr error
		}{
			"cancelled": {func(facade SlotReservationsConformanceFacade, id string) error {
				return facade.CancelHappening(ctx, user, space, id, "closed", "close")
			}, facade4calendarius.ErrRecurringHappeningClosed},
			"deleted": {func(facade SlotReservationsConformanceFacade, id string) error {
				return facade.DeleteHappeningRecord(ctx, space, id)
			}, facade4calendarius.ErrRecurringHappeningNotFound},
		} {
			t.Run(name, func(t *testing.T) {
				facade := newFacade(t)
				id := create(t, facade, ConformanceRecurringRequest("create-retry-closed"))
				held, released := reservation(18, 0, 30, "a", "a1"), reservation(19, 0, 30, "b", "b1")
				leased := reservation(20, 0, 30, "c", "c1")
				mustReserve(t, facade, id, held, calendariusmodels.SlotReservationAcquired)
				mustConfirm(t, facade, id, held, calendariusmodels.SlotReservationConfirmed)
				mustReserve(t, facade, id, released, calendariusmodels.SlotReservationAcquired)
				mustRelease(t, facade, id, released.Holder, released.RequestID, calendariusmodels.SlotReleaseRemoved)
				mustReserve(t, facade, id, leased, calendariusmodels.SlotReservationAcquired)
				if err := c.close(facade, id); err != nil {
					t.Fatalf("closing the Happening: %v", err)
				}
				// A retry whose response was lost still learns what it holds,
				// and a live lease can still be confirmed; a released pair is
				// a new request, refused like any new hold.
				mustReserve(t, facade, id, held, calendariusmodels.SlotReservationReplayed)
				mustConfirm(t, facade, id, held, calendariusmodels.SlotReservationReplayed)
				mustConfirm(t, facade, id, leased, calendariusmodels.SlotReservationConfirmed)
				mustRelease(t, facade, id, leased.Holder, leased.RequestID, calendariusmodels.SlotReleaseRemoved)
				for _, r := range []calendariusmodels.SlotReservation{released, reservation(20, 0, 30, "d", "d9")} {
					if got, err := reserve(facade, id, r); !errors.Is(err, c.newErr) || got != "" {
						t.Fatalf("ReserveSlot(%s) = (%q, %v), want %v", r.RequestID, got, err, c.newErr)
					}
				}
				// The hold is still listed and still blocks its resource on
				// another Happening.
				if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[a1]" || got[0].HappeningID != id {
					t.Fatalf("listed after closing = %+v", got)
				}
				another := create(t, facade, ConformanceRecurringRequest("create-retry-closed-other"))
				if got, err := reserve(facade, another, reservation(18, 15, 30, "d", "d1")); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
					t.Fatalf("ReserveSlot(another happening) = (%q, %v), want ErrSlotTaken", got, err)
				}
				changed := held
				changed.Minutes = 45
				if got, err := reserve(facade, id, changed); !errors.Is(err, facade4calendarius.ErrRequestIDConflict) || got != "" {
					t.Fatalf("ReserveSlot(changed) = (%q, %v), want ErrRequestIDConflict", got, err)
				}
				mustRelease(t, facade, id, held.Holder, held.RequestID, calendariusmodels.SlotReleaseRemoved)
				if got, err := reserve(facade, id, held); !errors.Is(err, c.newErr) || got != "" {
					t.Fatalf("ReserveSlot(released) = (%q, %v), want %v", got, err, c.newErr)
				}
			})
		}
	})

	t.Run("HoldsLieOnTheOriginalLocalDate", func(t *testing.T) {
		facade := newFacade(t)
		// An overnight slot, Thursday 23:00 for two hours: its part after
		// local midnight cannot be reserved.
		overnight := ConformanceRecurringRequest("create-overnight")
		overnight.Slots[0].Start, overnight.Slots[0].DurationMinutes = "23:00", 120
		night := create(t, facade, overnight)
		mustReserve(t, facade, night, reservation(23, 0, 60, "a", "a1"), calendariusmodels.SlotReservationAcquired)
		afterMidnight := reservation(0, 0, 30, "b", "b1")
		afterMidnight.StartsAt = afterMidnight.StartsAt.AddDate(0, 0, 1)
		for name, r := range map[string]calendariusmodels.SlotReservation{
			"across midnight": reservation(23, 45, 30, "b", "b1"),
			"after midnight":  afterMidnight,
		} {
			if got, err := reserve(facade, night, otherResource(r)); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) || got != "" {
				t.Errorf("%s: (%q, %v), want ErrInvalidRecurringRequest", name, got, err)
			}
		}
		// An occurrence moved to the next day cannot be reserved on its new
		// date: neither under its original date nor under the new one.
		id := create(t, facade, ConformanceRecurringRequest("create-moved-day"))
		friday := reservation(18, 0, 30, "c", "c1")
		friday.StartsAt = friday.StartsAt.AddDate(0, 0, 1)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", date, friday.StartsAt, "move-to-friday"); err != nil {
			t.Fatalf("RescheduleOccurrence() error = %v", err)
		}
		if got, err := reserve(facade, id, friday); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) || got != "" {
			t.Errorf("moved, original date: (%q, %v), want ErrInvalidRecurringRequest", got, err)
		}
		if result, err := facade.ReserveSlot(ctx, user, space, id, "0", "2026-10-23", friday, hold); !errors.Is(err, facade4calendarius.ErrOccurrenceNotFound) || result.Disposition != "" {
			t.Errorf("moved, new date: (%+v, %v), want ErrOccurrenceNotFound", result, err)
		}
	})

	t.Run("ReservationsBlockTheResourceAcrossHappeningsSlotsAndDays", func(t *testing.T) {
		facade := newFacade(t)
		first := create(t, facade, ConformanceRecurringRequest("create-resource-1"))
		second := create(t, facade, ConformanceRecurringRequest("create-resource-2"))
		twoSlots := ConformanceRecurringRequest("create-resource-3")
		twoSlots.Slots = append(twoSlots.Slots, calendariusmodels.RecurringWeeklySlot{
			ID: "late", Weekdays: []calendariusmodels.WeekdayCode{calendariusmodels.Thursday}, Start: "18:30", DurationMinutes: 60,
		})
		third := create(t, facade, twoSlots)
		// Thursday 18:00 in Dublin (IST, 17:00Z) is Friday 06:00 in Auckland
		// (NZDT): the same instant lies on the next day's record.
		auckland := ConformanceRecurringRequest("create-resource-4")
		auckland.TimeZone = "Pacific/Auckland"
		auckland.Slots[0].Weekdays = []calendariusmodels.WeekdayCode{calendariusmodels.Friday}
		auckland.Slots[0].Start = "06:00"
		nz := create(t, facade, auckland)

		// The later day record first: Auckland's Friday blocks Dublin's
		// Thursday.
		early := reservation(18, 0, 30, "e", "e1")
		if result, err := facade.ReserveSlot(ctx, user, space, nz, "0", "2026-10-23", early, hold); err != nil || result.Disposition != calendariusmodels.SlotReservationAcquired {
			t.Fatalf("ReserveSlot(Auckland first) = (%+v, %v)", result, err)
		}
		if got, err := reserve(facade, first, reservation(18, 0, 30, "a", "a0")); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
			t.Fatalf("ReserveSlot(Dublin after Auckland) = (%q, %v), want ErrSlotTaken", got, err)
		}
		if _, err := facade.ReleaseSlotReservation(ctx, user, space, nz, "0", "2026-10-23", early.Holder, early.RequestID); err != nil {
			t.Fatalf("ReleaseSlotReservation(Auckland) error = %v", err)
		}

		mustReserve(t, facade, first, reservation(18, 0, 30, "a", "a1"), calendariusmodels.SlotReservationAcquired)
		inAuckland := reservation(18, 0, 30, "b", "b1")
		for name, c := range map[string]struct {
			happeningID, slotID, localDate string
			r                              calendariusmodels.SlotReservation
		}{
			"another happening": {second, "0", date, reservation(18, 15, 30, "b", "b1")},
			"another slot":      {third, "late", date, reservation(18, 20, 30, "b", "b1")},
			"next day record":   {nz, "0", "2026-10-23", inAuckland},
		} {
			if result, err := facade.ReserveSlot(ctx, user, space, c.happeningID, c.slotID, c.localDate, c.r, hold); !errors.Is(err, facade4calendarius.ErrSlotTaken) || result.Disposition != "" {
				t.Errorf("%s: error = %v, want ErrSlotTaken", name, err)
			}
			if result, err := facade.ReserveSlot(ctx, user, space, c.happeningID, c.slotID, c.localDate, otherResource(c.r), hold); err != nil ||
				result.Disposition != calendariusmodels.SlotReservationAcquired {
				t.Errorf("%s, another resource: (%+v, %v)", name, result, err)
			}
		}
		// The holder of the resource may hold it on another happening too.
		mustReserve(t, facade, second, reservation(18, 0, 30, "a", "a2"), calendariusmodels.SlotReservationAcquired)
		// Every hold of the resource is listed, wherever it is stored.
		byResource := list(t, facade, calendariusmodels.SlotReservationQuery{Resource: ConformanceReservationResource})
		// Both start together: the order is by happening ID.
		want := "[a1 a2]"
		if second < first {
			want = "[a2 a1]"
		}
		if fmt.Sprint(requestIDs(byResource)) != want {
			t.Fatalf("listed by resource = %+v", byResource)
		}
		byHappening := list(t, facade, calendariusmodels.SlotReservationQuery{HappeningID: nz})
		if len(byHappening) != 1 || byHappening[0].LocalDate != "2026-10-23" || byHappening[0].Reservation.Resource.ItemID != "c_bob" {
			t.Fatalf("listed by happening = %+v", byHappening)
		}
	})

	t.Run("SpacesAreIsolated", func(t *testing.T) {
		facade := newFacade(t)
		const other = ConformanceSecondSpaceID
		here := create(t, facade, ConformanceRecurringRequest("create-isolated"))
		created, err := facade.CreateRecurringHappening(ctx, user, other, ConformanceRecurringRequest("create-isolated"))
		if err != nil {
			t.Fatalf("CreateRecurringHappening(%s) error = %v", other, err)
		}
		there := created.HappeningID
		mine := reservation(18, 0, 30, "a", "a1")
		mustReserve(t, facade, here, mine, calendariusmodels.SlotReservationAcquired)
		// The same contact ID over the same interval in another Space is
		// another contact: the first Space's hold does not block it.
		theirs := reservation(18, 0, 30, "b", "b1")
		if result, err := facade.ReserveSlot(ctx, user, other, there, "0", date, theirs, hold); err != nil || result.Disposition != calendariusmodels.SlotReservationAcquired {
			t.Fatalf("ReserveSlot(%s) = (%+v, %v), want acquired", other, result, err)
		}
		// A release named in one Space leaves the other Space's hold, even
		// with the other Space's happening ID.
		if _, err := facade.ReleaseSlotReservation(ctx, user, other, here, "0", date, mine.Holder, mine.RequestID); err != nil {
			t.Fatalf("ReleaseSlotReservation(%s) error = %v", other, err)
		}
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[a1]" || got[0].HappeningID != here {
			t.Fatalf("listed in %s = %+v", space, got)
		}
		query := calendariusmodels.SlotReservationQuery{From: time.Date(2026, time.October, 20, 0, 0, 0, 0, time.UTC)}
		query.To = query.From.AddDate(0, 0, 7)
		got, err := facade.ListSlotReservations(ctx, other, query)
		if err != nil || fmt.Sprint(requestIDs(got)) != "[b1]" || got[0].HappeningID != there {
			t.Fatalf("listed in %s = (%+v, %v)", other, got, err)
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
		west := create(t, facade, pagoPago)
		kiritimati := ConformanceRecurringRequest("create-kiritimati")
		kiritimati.TimeZone = "Pacific/Kiritimati"
		kiritimati.Slots[0].Weekdays = []calendariusmodels.WeekdayCode{calendariusmodels.Tuesday}
		kiritimati.Slots[0].Start = "00:00"
		east := create(t, facade, kiritimati)
		dateLine := func(holderID string) calendariusmodels.SlotReservation {
			return calendariusmodels.SlotReservation{
				StartsAt: time.Date(2026, time.December, 21, 10, 15, 0, 0, time.UTC), Minutes: 30,
				Resource: ConformanceReservationResource, Holder: holder(holderID), RequestID: "r1",
			}
		}
		// East first: the later, western date is blocked too.
		if result, err := facade.ReserveSlot(ctx, user, space, east, "0", "2026-12-22", dateLine("e"), hold); err != nil || result.Disposition != calendariusmodels.SlotReservationAcquired {
			t.Fatalf("ReserveSlot(Kiritimati first) = (%+v, %v)", result, err)
		}
		if result, err := facade.ReserveSlot(ctx, user, space, west, "0", "2026-12-20", dateLine("w"), hold); !errors.Is(err, facade4calendarius.ErrSlotTaken) || result.Disposition != "" {
			t.Fatalf("ReserveSlot(Pago Pago after Kiritimati) error = %v, want ErrSlotTaken", err)
		}
		if _, err := facade.ReleaseSlotReservation(ctx, user, space, east, "0", "2026-12-22", holder("e"), "r1"); err != nil {
			t.Fatalf("ReleaseSlotReservation(Kiritimati) error = %v", err)
		}
		// West first.
		if _, err := facade.ReserveSlot(ctx, user, space, west, "0", "2026-12-20", dateLine("a"), hold); err != nil {
			t.Fatalf("ReserveSlot(Pago Pago) error = %v", err)
		}
		if result, err := facade.ReserveSlot(ctx, user, space, east, "0", "2026-12-22", dateLine("b"), hold); !errors.Is(err, facade4calendarius.ErrSlotTaken) || result.Disposition != "" {
			t.Fatalf("ReserveSlot(Kiritimati) error = %v, want ErrSlotTaken", err)
		}
		// The hold is listed from either side of the date line.
		from := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{From: from, To: from.Add(time.Hour)}); len(got) != 1 || got[0].LocalDate != "2026-12-20" {
			t.Fatalf("listed = %+v", got)
		}
	})

	t.Run("ReleaseSlotReservationIsIdempotent", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-release"))
		a1 := reservation(18, 0, 30, "a", "a1")
		mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationAcquired)
		b1 := reservation(18, 0, 30, "b", "b1")
		if got, err := reserve(facade, id, b1); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
			t.Fatalf("ReserveSlot(taken) error = %v", err)
		}
		// Another holder's or another request's release leaves it in place.
		mustRelease(t, facade, id, holder("b"), "a1", calendariusmodels.SlotReleaseAbsent)
		mustRelease(t, facade, id, holder("a"), "a9", calendariusmodels.SlotReleaseAbsent)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); len(got) != 1 {
			t.Fatalf("after foreign releases = %+v", got)
		}
		mustRelease(t, facade, id, a1.Holder, "a1", calendariusmodels.SlotReleaseRemoved)
		mustRelease(t, facade, id, a1.Holder, "a1", calendariusmodels.SlotReleaseAbsent) // releasing again changes nothing
		mustNotConfirm(t, facade, id, a1)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); len(got) != 0 {
			t.Fatalf("after release = %+v", got)
		}
		// A confirmed hold is released the same way.
		mustReserve(t, facade, id, b1, calendariusmodels.SlotReservationAcquired)
		mustConfirm(t, facade, id, b1, calendariusmodels.SlotReservationConfirmed)
		mustRelease(t, facade, id, b1.Holder, b1.RequestID, calendariusmodels.SlotReleaseRemoved)
		mustReserve(t, facade, id, reservation(18, 0, 30, "c", "c1"), calendariusmodels.SlotReservationAcquired)
	})

	t.Run("LeasesExpireAndStopBlocking", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-expiry"))
		a1, b1 := reservation(18, 0, 30, "a", "a1"), reservation(18, 0, 30, "b", "b1")
		mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationAcquired)
		another := create(t, facade, ConformanceRecurringRequest("create-expiry-other"))
		// Until ExpiresAt the lease blocks and is listed.
		facade.AdvanceClock(hold - time.Minute)
		if got, err := reserve(facade, another, b1); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
			t.Fatalf("ReserveSlot(before expiry) = (%q, %v), want ErrSlotTaken", got, err)
		}
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[a1]" {
			t.Fatalf("listed before expiry = %+v", got)
		}
		// From ExpiresAt on it blocks nothing and is not listed.
		facade.AdvanceClock(time.Minute)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); len(got) != 0 {
			t.Fatalf("listed at expiry = %+v", got)
		}
		mustReserve(t, facade, another, b1, calendariusmodels.SlotReservationAcquired)
		// A reserve of the expired pair is a new request: here the interval
		// is taken now.
		if got, err := reserve(facade, id, a1); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
			t.Fatalf("ReserveSlot(expired pair) = (%q, %v), want ErrSlotTaken", got, err)
		}
		mustNotConfirm(t, facade, id, a1)
		// An expired lease of a free interval is a new lease.
		c1 := reservation(19, 0, 30, "c", "c1")
		first := mustReserve(t, facade, id, c1, calendariusmodels.SlotReservationAcquired)
		facade.AdvanceClock(hold)
		if again := mustReserve(t, facade, id, c1, calendariusmodels.SlotReservationAcquired); !again.ExpiresAt.After(first.ExpiresAt) {
			t.Fatalf("a new lease must end later: %v, then %v", first.ExpiresAt, again.ExpiresAt)
		}
	})

	t.Run("ConfirmMakesTheHoldPermanent", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-confirm"))
		a1 := reservation(18, 0, 30, "a", "a1")
		mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationAcquired)
		mustConfirm(t, facade, id, a1, calendariusmodels.SlotReservationConfirmed)
		mustConfirm(t, facade, id, a1, calendariusmodels.SlotReservationReplayed)
		facade.AdvanceClock(48 * time.Hour)
		if replayed := mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationReplayed); !replayed.Confirmed() {
			t.Fatalf("replay of a confirmed hold = %+v", replayed)
		}
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[a1]" || !got[0].Reservation.Confirmed() {
			t.Fatalf("listed long after confirming = %+v", got)
		}
		if got, err := reserve(facade, id, reservation(18, 0, 30, "b", "b1")); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
			t.Fatalf("a confirmed hold must block: (%q, %v)", got, err)
		}
		// A live lease on a cancelled occurrence is confirmed all the same.
		c1 := reservation(19, 0, 30, "c", "c1")
		mustReserve(t, facade, id, c1, calendariusmodels.SlotReservationAcquired)
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", date, "", "cancel-confirm"); err != nil {
			t.Fatalf("CancelOccurrence() error = %v", err)
		}
		mustConfirm(t, facade, id, c1, calendariusmodels.SlotReservationConfirmed)
		mustNotConfirm(t, facade, id, reservation(20, 0, 30, "z", "never"))
	})

	t.Run("ConfirmAfterExpiry", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-confirm-late"))
		// Thursday 18:00 in Dublin is Friday 06:00 in Auckland, stored on
		// another day record, so holding it there writes nothing on date's.
		auckland := ConformanceRecurringRequest("create-confirm-late-nz")
		auckland.TimeZone = "Pacific/Auckland"
		auckland.Slots[0].Weekdays = []calendariusmodels.WeekdayCode{calendariusmodels.Friday}
		auckland.Slots[0].Start = "06:00"
		nz := create(t, facade, auckland)
		free, taken, cancelled := reservation(17, 0, 30, "a", "a1"), reservation(18, 0, 30, "b", "b1"), reservation(19, 0, 30, "c", "c1")
		mustReserve(t, facade, id, free, calendariusmodels.SlotReservationAcquired)
		mustReserve(t, facade, id, taken, calendariusmodels.SlotReservationAcquired)
		facade.AdvanceClock(hold)
		// Another holder takes b1's interval on the other day record.
		if result, err := facade.ReserveSlot(ctx, user, space, nz, "0", "2026-10-23", reservation(18, 0, 30, "x", "x1"), hold); err != nil ||
			result.Disposition != calendariusmodels.SlotReservationAcquired {
			t.Fatalf("ReserveSlot(Auckland) = (%+v, %v)", result, err)
		}
		// With no reservation write on its day record since it expired, an
		// expired lease is confirmed while its interval is free and refused
		// when it is not.
		mustNotConfirm(t, facade, id, taken)
		mustConfirm(t, facade, id, free, calendariusmodels.SlotReservationConfirmed)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{HappeningID: id}); fmt.Sprint(requestIDs(got)) != "[a1]" {
			t.Fatalf("listed after a late confirm = %+v", got)
		}
		// Nor is an expired lease confirmed on an occurrence that no longer
		// takes new holds.
		mustReserve(t, facade, id, cancelled, calendariusmodels.SlotReservationAcquired)
		facade.AdvanceClock(hold)
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", date, "", "cancel-late"); err != nil {
			t.Fatalf("CancelOccurrence() error = %v", err)
		}
		mustNotConfirm(t, facade, id, cancelled)
	})

	t.Run("LateDuplicatesOnlyLease", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-late"))
		// The consumer reserves a1, releases it, and a delayed duplicate of
		// the reserve arrives afterwards: it takes a new lease that lapses.
		a1 := reservation(18, 0, 30, "a", "a1")
		mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationAcquired)
		mustRelease(t, facade, id, a1.Holder, a1.RequestID, calendariusmodels.SlotReleaseRemoved)
		mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationAcquired)
		facade.AdvanceClock(hold)
		mustReserve(t, facade, id, reservation(18, 0, 30, "b", "b1"), calendariusmodels.SlotReservationAcquired)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[b1]" {
			t.Fatalf("listed after the duplicate lapsed = %+v", got)
		}
		mustNotConfirm(t, facade, id, a1)

		// A full day; the consumer's reserve r stalls, it releases r (nothing
		// is stored yet), someone frees capacity, then r commits: r holds a
		// lease that lapses, and never becomes permanent unconfirmed.
		full := create(t, facade, ConformanceRecurringRequest("create-late-full"))
		facade.AdvanceClock(hold) // b1 lapses too
		for i := range calendariusmodels.SlotReservationsPerDayMax {
			held := mustReserve(t, facade, full, reservation(10, 0, 30, "f", fmt.Sprintf("f%d", i)), calendariusmodels.SlotReservationAcquired)
			if i > 0 {
				mustConfirm(t, facade, full, held, calendariusmodels.SlotReservationConfirmed)
			}
		}
		r := reservation(20, 0, 30, "r", "r1")
		mustRelease(t, facade, full, r.Holder, r.RequestID, calendariusmodels.SlotReleaseAbsent)
		if got, err := reserve(facade, full, r); !errors.Is(err, facade4calendarius.ErrDayReservationCapacity) || got != "" {
			t.Fatalf("ReserveSlot(full day) = (%q, %v)", got, err)
		}
		mustRelease(t, facade, full, holder("f"), "f0", calendariusmodels.SlotReleaseRemoved)
		mustReserve(t, facade, full, r, calendariusmodels.SlotReservationAcquired) // the stalled reserve commits
		facade.AdvanceClock(hold)
		taker := reservation(20, 0, 30, "t", "t1")
		mustReserve(t, facade, full, taker, calendariusmodels.SlotReservationAcquired)
		mustNotConfirm(t, facade, full, r)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{HappeningID: full, Resource: ConformanceReservationResource}); len(got) != calendariusmodels.SlotReservationsPerDayMax {
			t.Fatalf("listed on the full day = %d holds, want %d", len(got), calendariusmodels.SlotReservationsPerDayMax)
		}
	})

	t.Run("CancelledOccurrenceRefusesNewHoldsOnly", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-cancelled"))
		a1 := reservation(18, 0, 30, "a", "a1")
		mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationAcquired)
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", date, "", "cancel-1"); err != nil {
			t.Fatalf("CancelOccurrence() error = %v", err)
		}
		// New holds are refused before availability is checked; a replay
		// still answers, and the hold stays listed and blocking.
		for _, r := range []calendariusmodels.SlotReservation{reservation(19, 0, 30, "b", "b1"), reservation(18, 0, 30, "b", "b1")} {
			if got, err := reserve(facade, id, r); !errors.Is(err, facade4calendarius.ErrOccurrenceCancelled) || got != "" {
				t.Fatalf("ReserveSlot(%s) on a cancelled occurrence: error = %v", r.RequestID, err)
			}
		}
		mustReserve(t, facade, id, a1, calendariusmodels.SlotReservationReplayed)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[a1]" {
			t.Fatalf("listed on a cancelled occurrence = %+v", got)
		}
		another := create(t, facade, ConformanceRecurringRequest("create-cancelled-other"))
		if got, err := reserve(facade, another, reservation(18, 15, 30, "d", "d1")); !errors.Is(err, facade4calendarius.ErrSlotTaken) || got != "" {
			t.Fatalf("a hold on a cancelled occurrence must block another happening: (%q, %v)", got, err)
		}
		// A reschedule reinstates the occurrence: it takes new holds again.
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", date, a1.StartsAt.Add(time.Hour), "reinstate"); err != nil {
			t.Fatalf("RescheduleOccurrence() error = %v", err)
		}
		mustReserve(t, facade, id, reservation(19, 0, 30, "b", "b1"), calendariusmodels.SlotReservationAcquired)
		// A closed Happening refuses reservations, keeps listing its holds and
		// still lets a holder release.
		if err := facade.CancelHappening(ctx, user, space, id, "closed", "close"); err != nil {
			t.Fatalf("CancelHappening() error = %v", err)
		}
		if got, err := reserve(facade, id, reservation(20, 0, 30, "c", "c1")); !errors.Is(err, facade4calendarius.ErrRecurringHappeningClosed) || got != "" {
			t.Fatalf("ReserveSlot(closed) error = %v", err)
		}
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[a1 b1]" {
			t.Fatalf("listed on a closed happening = %+v", got)
		}
		for _, r := range []calendariusmodels.SlotReservation{a1, reservation(19, 0, 30, "b", "b1")} {
			if _, err := facade.ReleaseSlotReservation(ctx, user, space, id, "0", date, r.Holder, r.RequestID); err != nil {
				t.Fatalf("ReleaseSlotReservation(closed) error = %v", err)
			}
		}
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); len(got) != 0 {
			t.Fatalf("after releases on a closed happening = %+v", got)
		}
	})

	t.Run("ReservationsLeaveRequestIDsAlone", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-history"))
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", date, "", "C1"); err != nil {
			t.Fatalf("CancelOccurrence(C1) error = %v", err)
		}
		reinstated := time.Date(2026, time.October, 22, 19, 0, 0, 0, dublin)
		if err := facade.RescheduleOccurrence(ctx, user, space, id, "0", date, reinstated, "R1"); err != nil {
			t.Fatalf("RescheduleOccurrence(R1) error = %v", err)
		}
		for i := range calendariusmodels.RecurringRequestIDHistoryMin + 1 {
			r := reservation(10, 0, 30, "s", fmt.Sprintf("h%d", i))
			mustReserve(t, facade, id, r, calendariusmodels.SlotReservationAcquired)
			mustRelease(t, facade, id, r.Holder, r.RequestID, calendariusmodels.SlotReleaseRemoved)
		}
		// A late retry of C1 must not cancel the reinstated occurrence: the
		// reservations recorded nothing in the occurrence's request IDs.
		if err := facade.CancelOccurrence(ctx, user, space, id, "0", date, "", "C1"); err != nil {
			t.Fatalf("CancelOccurrence(C1 retry) error = %v", err)
		}
		from := time.Date(2026, time.October, 22, 0, 0, 0, 0, time.UTC)
		occurrences, err := facade.ExpandOccurrences(ctx, space, id, "", from, from.AddDate(0, 0, 1))
		if err != nil || len(occurrences) != 1 || occurrences[0].Cancelled || !occurrences[0].Start.Equal(reinstated) {
			t.Fatalf("after reservations and a C1 retry = (%+v, %v)", occurrences, err)
		}
	})

	t.Run("HolderAndRequestIDDoNotCollide", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-collide"))
		// Each pair spells the same string when holder item ID and request ID
		// are joined naively (with "_" or nothing): releasing the first must
		// leave the second.
		for i, pair := range [][2][2]string{
			{{"a_b", "c"}, {"a", "b_c"}},
			{{"ab", "c"}, {"a", "bc"}},
		} {
			first := reservation(10+i, 0, 30, pair[0][0], pair[0][1])
			mustReserve(t, facade, id, first, calendariusmodels.SlotReservationAcquired)
			mustReserve(t, facade, id, otherResource(reservation(10+i, 0, 30, pair[1][0], pair[1][1])), calendariusmodels.SlotReservationAcquired)
			mustRelease(t, facade, id, first.Holder, first.RequestID, calendariusmodels.SlotReleaseRemoved)
		}
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[b_c bc]" {
			t.Fatalf("listed = %+v", got)
		}
	})

	t.Run("DayReservationCapacity", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-capacity"))
		other := create(t, facade, ConformanceRecurringRequest("create-capacity-other"))
		// One holder may overlap itself, so every hold is the same interval.
		// The cap is per Space and local date: holds of every Happening count.
		for i := range calendariusmodels.SlotReservationsPerDayMax {
			on := id
			if i%2 == 1 {
				on = other
			}
			mustReserve(t, facade, on, reservation(18, 0, 30, "a", fmt.Sprintf("r%d", i)), calendariusmodels.SlotReservationAcquired)
		}
		over := reservation(18, 0, 30, "a", "over")
		for _, on := range []string{id, other} {
			if got, err := reserve(facade, on, over); !errors.Is(err, facade4calendarius.ErrDayReservationCapacity) || got != "" {
				t.Fatalf("ReserveSlot(over capacity) error = %v", err)
			}
		}
		mustReserve(t, facade, id, reservation(18, 0, 30, "a", "r0"), calendariusmodels.SlotReservationReplayed)
		mustRelease(t, facade, id, holder("a"), "r0", calendariusmodels.SlotReleaseRemoved)
		mustReserve(t, facade, id, over, calendariusmodels.SlotReservationAcquired)
		// Expired leases count toward nothing: once they lapse the day takes
		// new holds again.
		facade.AdvanceClock(hold)
		mustReserve(t, facade, other, reservation(18, 0, 30, "a", "after"), calendariusmodels.SlotReservationAcquired)
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); fmt.Sprint(requestIDs(got)) != "[after]" {
			t.Fatalf("listed after the leases lapsed = %d holds", len(got))
		}
	})

	t.Run("ListSlotReservationsRange", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-list"))
		mustReserve(t, facade, id, reservation(18, 0, 30, "a", "a1"), calendariusmodels.SlotReservationAcquired) // 17:00Z
		at := func(hour, minute int) time.Time {
			return time.Date(2026, time.October, 22, hour, minute, 0, 0, time.UTC)
		}
		for name, c := range map[string]struct {
			from, to time.Time
			want     int
		}{
			"overlapping start": {at(16, 0), at(17, 1), 1},
			"overlapping end":   {at(17, 29), at(20, 0), 1},
			"ends at from":      {at(17, 30), at(20, 0), 0},
			"starts at to":      {at(16, 0), at(17, 0), 0},
		} {
			if got := list(t, facade, calendariusmodels.SlotReservationQuery{From: c.from, To: c.to}); len(got) != c.want {
				t.Errorf("%s: listed = %+v, want %d", name, got, c.want)
			}
		}
		for name, query := range map[string]calendariusmodels.SlotReservationQuery{
			"empty range":         {From: at(17, 0), To: at(17, 0)},
			"range too long":      {From: at(0, 0), To: at(0, 0).Add(calendariusmodels.SlotReservationListMaxRange + time.Minute)},
			"not a contact":       {From: at(0, 0), To: at(23, 0), Resource: holder("a")},
			"malformed happening": {From: at(0, 0), To: at(23, 0), HappeningID: "a/b"},
		} {
			if _, err := facade.ListSlotReservations(ctx, space, query); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) {
				t.Errorf("%s: error = %v, want ErrInvalidRecurringRequest", name, err)
			}
		}
		if _, err := facade.ListSlotReservations(ctx, "bad-space", calendariusmodels.SlotReservationQuery{From: at(0, 0), To: at(23, 0)}); !errors.Is(err, calendariusmodels.ErrInvalidRecurringRequest) {
			t.Errorf("malformed space: error = %v, want ErrInvalidRecurringRequest", err)
		}
	})

	t.Run("SlotReservationErrors", func(t *testing.T) {
		facade := newFacade(t)
		id := create(t, facade, ConformanceRecurringRequest("create-reserve-errors"))
		ok := reservation(18, 0, 30, "a", "r1")
		notThursday := ok
		notThursday.StartsAt = notThursday.StartsAt.AddDate(0, 0, 1)
		withRequestID := func(r calendariusmodels.SlotReservation, requestID string) calendariusmodels.SlotReservation {
			r.RequestID = requestID
			return r
		}
		reserveFor := func(userID, spaceID, happeningID, slotID, localDate string, r calendariusmodels.SlotReservation, d time.Duration) func() (any, error) {
			return func() (any, error) {
				return facade.ReserveSlot(ctx, userID, spaceID, happeningID, slotID, localDate, r, d)
			}
		}
		reserveAs := func(userID, spaceID, happeningID, slotID, localDate string, r calendariusmodels.SlotReservation) func() (any, error) {
			return reserveFor(userID, spaceID, happeningID, slotID, localDate, r, hold)
		}
		// Each pair method returns its zero result with an error.
		release := func(userID, spaceID, happeningID, slotID, localDate string, h coretypes.ItemRef, requestID string) func() (any, error) {
			return func() (any, error) {
				return facade.ReleaseSlotReservation(ctx, userID, spaceID, happeningID, slotID, localDate, h, requestID)
			}
		}
		confirmAs := func(userID, spaceID, happeningID, slotID, localDate string, h coretypes.ItemRef, requestID string) func() (any, error) {
			return func() (any, error) {
				return facade.ConfirmSlotReservation(ctx, userID, spaceID, happeningID, slotID, localDate, h, requestID)
			}
		}
		for name, c := range map[string]struct {
			call func() (any, error)
			want error
		}{
			"unknown slot":              {reserveAs(user, space, id, "9", date, ok), facade4calendarius.ErrRecurringHappeningNotFound},
			"unknown happening":         {reserveAs(user, space, "missing", "0", date, ok), facade4calendarius.ErrRecurringHappeningNotFound},
			"malformed happening":       {reserveAs(user, space, "a/b", "0", date, ok), calendariusmodels.ErrInvalidRecurringRequest},
			"not an occurrence":         {reserveAs(user, space, id, "0", "2026-10-23", notThursday), facade4calendarius.ErrOccurrenceNotFound},
			"bad date":                  {reserveAs(user, space, id, "0", "22-10-2026", ok), calendariusmodels.ErrInvalidRecurringRequest},
			"no slot":                   {reserveAs(user, space, id, "", date, ok), calendariusmodels.ErrInvalidRecurringRequest},
			"malformed space":           {reserveAs(user, "bad-space", id, "0", date, ok), calendariusmodels.ErrInvalidRecurringRequest},
			"outsider":                  {reserveAs(RecurringScheduleConformanceOutsiderID, space, id, "0", date, ok), facade4calendarius.ErrEventHappeningUnauthorized},
			"blank user":                {reserveAs("", space, id, "0", date, ok), facade4calendarius.ErrEventHappeningUnauthorized},
			"whitespace user":           {reserveAs("  ", space, id, "0", date, ok), facade4calendarius.ErrEventHappeningUnauthorized},
			"no hold":                   {reserveFor(user, space, id, "0", date, ok, 0), calendariusmodels.ErrInvalidRecurringRequest},
			"hold too short":            {reserveFor(user, space, id, "0", date, ok, calendariusmodels.SlotReservationHoldMin-time.Second), calendariusmodels.ErrInvalidRecurringRequest},
			"hold too long":             {reserveFor(user, space, id, "0", date, ok, calendariusmodels.SlotReservationHoldMax+time.Second), calendariusmodels.ErrInvalidRecurringRequest},
			"bad UTF-8 request ID":      {reserveAs(user, space, id, "0", date, withRequestID(ok, "r\xff")), calendariusmodels.ErrInvalidRecurringRequest},
			"control in request ID":     {reserveAs(user, space, id, "0", date, withRequestID(ok, "r\x00")), calendariusmodels.ErrInvalidRecurringRequest},
			"spaced request ID":         {reserveAs(user, space, id, "0", date, withRequestID(ok, " r1")), calendariusmodels.ErrInvalidRecurringRequest},
			"reserved happening ID":     {reserveAs(user, space, "..", "0", date, ok), calendariusmodels.ErrInvalidRecurringRequest},
			"release bad request ID":    {release(user, space, id, "0", date, holder("a"), "r\xff"), calendariusmodels.ErrInvalidRecurringRequest},
			"release no happening":      {release(user, space, "", "0", date, holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"release no slot":           {release(user, space, id, "", date, holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"release no holder":         {release(user, space, id, "0", date, coretypes.ItemRef{}, "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"release no request ID":     {release(user, space, id, "0", date, holder("a"), ""), calendariusmodels.ErrInvalidRecurringRequest},
			"release bad date":          {release(user, space, id, "0", "22-10-2026", holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"release malformed space":   {release(user, "bad-space", id, "0", date, holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"release outsider":          {release(RecurringScheduleConformanceOutsiderID, space, id, "0", date, holder("a"), "r1"), facade4calendarius.ErrEventHappeningUnauthorized},
			"release blank user":        {release("", space, id, "0", date, holder("a"), "r1"), facade4calendarius.ErrEventHappeningUnauthorized},
			"release whitespace user":   {release("  ", space, id, "0", date, holder("a"), "r1"), facade4calendarius.ErrEventHappeningUnauthorized},
			"confirm bad request ID":    {confirmAs(user, space, id, "0", date, holder("a"), "r\xff"), calendariusmodels.ErrInvalidRecurringRequest},
			"confirm no happening":      {confirmAs(user, space, "", "0", date, holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"confirm no slot":           {confirmAs(user, space, id, "", date, holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"confirm no holder":         {confirmAs(user, space, id, "0", date, coretypes.ItemRef{}, "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"confirm bad date":          {confirmAs(user, space, id, "0", "22-10-2026", holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"confirm malformed space":   {confirmAs(user, "bad-space", id, "0", date, holder("a"), "r1"), calendariusmodels.ErrInvalidRecurringRequest},
			"confirm outsider":          {confirmAs(RecurringScheduleConformanceOutsiderID, space, id, "0", date, holder("a"), "r1"), facade4calendarius.ErrEventHappeningUnauthorized},
			"confirm blank user":        {confirmAs("", space, id, "0", date, holder("a"), "r1"), facade4calendarius.ErrEventHappeningUnauthorized},
			"confirm nothing held":      {confirmAs(user, space, id, "0", date, holder("a"), "r1"), facade4calendarius.ErrSlotReservationExpired},
			"confirm unknown happening": {confirmAs(user, space, "missing", "0", date, holder("a"), "r1"), facade4calendarius.ErrSlotReservationExpired},
		} {
			func() {
				defer func() {
					if p := recover(); p != nil {
						t.Errorf("%s: panicked: %v", name, p)
					}
				}()
				result, err := c.call()
				if !errors.Is(err, c.want) {
					t.Errorf("%s: error = %v, want %v", name, err, c.want)
				}
				switch result := result.(type) {
				case calendariusmodels.SlotReservationMutation:
					if result != (calendariusmodels.SlotReservationMutation{}) {
						t.Errorf("%s: result = %+v, want none", name, result)
					}
				case calendariusmodels.SlotReleaseMutation:
					if result != (calendariusmodels.SlotReleaseMutation{}) {
						t.Errorf("%s: result = %+v, want none", name, result)
					}
				}
			}()
		}
		// A release of a pair nothing holds succeeds, on any happening.
		for _, happeningID := range []string{id, "missing"} {
			mustRelease(t, facade, happeningID, holder("a"), "r1", calendariusmodels.SlotReleaseAbsent)
		}
		if got := list(t, facade, calendariusmodels.SlotReservationQuery{}); len(got) != 0 {
			t.Fatalf("refused calls stored = %+v", got)
		}
	})
}
