package facade4calendariustest

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
)

// referenceRecurringFacade is a minimal in-memory provider proving the
// conformance suite is satisfiable.
type referenceRecurringFacade struct {
	happenings map[string]*referenceRecurring
}

type referenceRecurring struct {
	spaceID     string
	request     calendariusmodels.CreateRecurringHappeningRequest
	fingerprint string
	active      bool
	cancelled   map[string]bool      // slotID/date
	moved       map[string]time.Time // slotID/date
	applied     map[string]bool      // slotID/date/requestID and participants/requestID
	version     int64
}

// apply runs the part of a mutation every provider orders the same way: a
// replayed key is a no-op, then the expected version is checked, then the
// change, its request ID and one version increment are stored together.
func (h *referenceRecurring) apply(key string, options calendariusmodels.RecurringMutationOptions, change func()) error {
	if h.applied[key] {
		return nil
	}
	if options.ExpectedVersion != nil && *options.ExpectedVersion != h.version {
		return facade4calendarius.ErrEventHappeningVersionConflict
	}
	if h.version >= calendariusmodels.EventHappeningMaxSafeInteger {
		return facade4calendarius.ErrEventHappeningVersionConflict
	}
	h.applied[key] = true
	h.version++
	change()
	return nil
}

var _ facade4calendarius.RecurringScheduleFacade = (*referenceRecurringFacade)(nil)

func (f *referenceRecurringFacade) authorize(userID, spaceID string) error {
	if err := calendariusmodels.ValidateRecurringSpaceID(spaceID); err != nil {
		return err
	}
	if userID != RecurringScheduleConformanceUserID || spaceID != RecurringScheduleConformanceSpaceID && spaceID != ConformanceSecondSpaceID {
		return facade4calendarius.ErrEventHappeningUnauthorized
	}
	return nil
}

func (f *referenceRecurringFacade) CreateRecurringHappening(_ context.Context, userID, spaceID string, request calendariusmodels.CreateRecurringHappeningRequest) (calendariusmodels.RecurringHappeningMutation, error) {
	if err := f.authorize(userID, spaceID); err != nil {
		return calendariusmodels.RecurringHappeningMutation{}, err
	}
	if err := request.Validate(); err != nil {
		return calendariusmodels.RecurringHappeningMutation{}, err
	}
	result := calendariusmodels.RecurringHappeningMutation{HappeningID: "h-" + spaceID + "-" + request.RequestID, Disposition: calendariusmodels.RecurringHappeningCreated}
	for i := range request.Slots {
		result.SlotIDs = append(result.SlotIDs, request.SlotID(i))
	}
	if existing := f.happenings[result.HappeningID]; existing != nil {
		if existing.fingerprint != request.Fingerprint() {
			return calendariusmodels.RecurringHappeningMutation{}, facade4calendarius.ErrRequestIDConflict
		}
		result.Disposition = calendariusmodels.RecurringHappeningReused
		return result, nil
	}
	f.happenings[result.HappeningID] = &referenceRecurring{
		spaceID: spaceID, request: request, fingerprint: request.Fingerprint(), active: true,
		cancelled: map[string]bool{}, moved: map[string]time.Time{}, applied: map[string]bool{},
	}
	return result, nil
}

func (f *referenceRecurringFacade) occurrence(userID, spaceID, happeningID, slotID, localDate, requestID string) (*referenceRecurring, time.Time, error) {
	if err := f.authorize(userID, spaceID); err != nil {
		return nil, time.Time{}, err
	}
	if err := calendariusmodels.ValidateRecurringRequestID(requestID); err != nil {
		return nil, time.Time{}, err
	}
	date, err := time.Parse(time.DateOnly, localDate)
	if err != nil {
		return nil, time.Time{}, calendariusmodels.ErrInvalidRecurringRequest
	}
	h, slot, err := f.openSlot(spaceID, happeningID, slotID)
	if err != nil {
		return nil, time.Time{}, err
	}
	start, ok := referenceSlotStart(h.request, slot, date)
	if !ok {
		return nil, time.Time{}, facade4calendarius.ErrOccurrenceNotFound
	}
	return h, start, nil
}

// openSlot finds slotID of an open Happening of spaceID, whatever its
// schedule says about any date.
func (f *referenceRecurringFacade) openSlot(spaceID, happeningID, slotID string) (*referenceRecurring, calendariusmodels.RecurringWeeklySlot, error) {
	h := f.happenings[happeningID]
	if h == nil || h.spaceID != spaceID {
		return nil, calendariusmodels.RecurringWeeklySlot{}, facade4calendarius.ErrRecurringHappeningNotFound
	}
	for i, slot := range h.request.Slots {
		if h.request.SlotID(i) != slotID {
			continue
		}
		if !h.active {
			return nil, slot, facade4calendarius.ErrRecurringHappeningClosed
		}
		return h, slot, nil
	}
	return nil, calendariusmodels.RecurringWeeklySlot{}, facade4calendarius.ErrRecurringHappeningNotFound
}

func referenceSlotStart(request calendariusmodels.CreateRecurringHappeningRequest, slot calendariusmodels.RecurringWeeklySlot, date time.Time) (time.Time, bool) {
	if date.Format(time.DateOnly) < request.StartDate {
		return time.Time{}, false
	}
	for _, code := range slot.Weekdays {
		if weekday, _ := code.GoWeekday(); weekday == date.Weekday() {
			loc, _ := calendariusmodels.LoadRecurringTimeZone(request.TimeZone)
			clock, _ := time.Parse("15:04", slot.Start)
			return calendariusmodels.ResolveLocalTime(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), loc), true
		}
	}
	return time.Time{}, false
}

func (f *referenceRecurringFacade) CancelOccurrence(_ context.Context, userID, spaceID, happeningID, slotID, localDate, _, requestID string) error {
	h, _, err := f.occurrence(userID, spaceID, happeningID, slotID, localDate, requestID)
	if err != nil {
		return err
	}
	return h.apply(slotID+"/"+localDate+"/"+requestID, calendariusmodels.RecurringMutationOptions{}, func() {
		h.cancelled[slotID+"/"+localDate] = true
	})
}

func (f *referenceRecurringFacade) RescheduleOccurrence(ctx context.Context, userID, spaceID, happeningID, slotID, localDate string, newStart time.Time, requestID string) error {
	return f.RescheduleOccurrenceWithOptions(ctx, userID, spaceID, happeningID, slotID, localDate, newStart, requestID, calendariusmodels.RecurringMutationOptions{})
}

func (f *referenceRecurringFacade) RescheduleOccurrenceWithOptions(_ context.Context, userID, spaceID, happeningID, slotID, localDate string, newStart time.Time, requestID string, options calendariusmodels.RecurringMutationOptions) error {
	if err := options.Validate(); err != nil {
		return err
	}
	h, original, err := f.occurrence(userID, spaceID, happeningID, slotID, localDate, requestID)
	if err != nil {
		return err
	}
	if shift := newStart.Sub(original); shift > calendariusmodels.OccurrenceRescheduleMaxShift || -shift > calendariusmodels.OccurrenceRescheduleMaxShift {
		return calendariusmodels.ErrInvalidRecurringRequest
	}
	loc, _ := calendariusmodels.LoadRecurringTimeZone(h.request.TimeZone)
	if err = calendariusmodels.ValidateOccurrenceStart(newStart, loc); err != nil {
		return err
	}
	return h.apply(slotID+"/"+localDate+"/"+requestID, options, func() {
		delete(h.cancelled, slotID+"/"+localDate)
		h.moved[slotID+"/"+localDate] = newStart
	})
}

func (f *referenceRecurringFacade) SetParticipants(ctx context.Context, userID, spaceID, happeningID string, participants []string, requestID string) error {
	return f.SetParticipantsWithOptions(ctx, userID, spaceID, happeningID, participants, requestID, calendariusmodels.RecurringMutationOptions{})
}

func (f *referenceRecurringFacade) SetParticipantsWithOptions(_ context.Context, userID, spaceID, happeningID string, participants []string, requestID string, options calendariusmodels.RecurringMutationOptions) error {
	if err := options.Validate(); err != nil {
		return err
	}
	if err := f.authorize(userID, spaceID); err != nil {
		return err
	}
	if err := calendariusmodels.ValidateRecurringParticipants(participants); err != nil {
		return err
	}
	h := f.happenings[happeningID]
	if h == nil {
		return facade4calendarius.ErrRecurringHappeningNotFound
	}
	if err := calendariusmodels.ValidateRecurringRequestID(requestID); err != nil {
		return err
	}
	return h.apply("participants/"+requestID, options, func() {
		h.request.Participants = append([]string(nil), participants...)
	})
}

func (f *referenceRecurringFacade) CancelHappening(_ context.Context, userID, spaceID, happeningID, _, requestID string) error {
	if err := f.authorize(userID, spaceID); err != nil {
		return err
	}
	h := f.happenings[happeningID]
	if h == nil {
		return facade4calendarius.ErrRecurringHappeningNotFound
	}
	h.active = false
	return calendariusmodels.ValidateRecurringRequestID(requestID)
}

func (f *referenceRecurringFacade) ListActiveRecurring(context.Context, string) ([]calendariusmodels.RecurringHappening, error) {
	return nil, nil
}

func (f *referenceRecurringFacade) GetRecurring(_ context.Context, spaceID, happeningID string) (calendariusmodels.RecurringHappening, error) {
	h := f.happenings[happeningID]
	if h == nil {
		return calendariusmodels.RecurringHappening{}, facade4calendarius.ErrRecurringHappeningNotFound
	}
	return calendariusmodels.RecurringHappening{
		ID: happeningID, SpaceID: spaceID, Active: h.active,
		Extensions: h.request.Extensions, Participants: h.request.Participants, Version: h.version,
	}, nil
}

func (f *referenceRecurringFacade) SetExtensionData(_ context.Context, spaceID, happeningID, extensionID string, data json.RawMessage) error {
	if err := calendariusmodels.ValidateRecurringSpaceID(spaceID); err != nil {
		return err
	}
	if err := calendariusmodels.ValidateRecurringHappeningID(happeningID); err != nil {
		return err
	}
	if strings.TrimSpace(extensionID) == "" {
		return calendariusmodels.ErrInvalidRecurringRequest
	}
	if err := calendariusmodels.ValidateRecurringExtensionData(data); err != nil {
		return err
	}
	return nil
}

func (f *referenceRecurringFacade) ExpandOccurrences(_ context.Context, _, happeningID, _ string, from, to time.Time) ([]calendariusmodels.Occurrence, error) {
	h := f.happenings[happeningID]
	if h == nil {
		return nil, facade4calendarius.ErrRecurringHappeningNotFound
	}
	var result []calendariusmodels.Occurrence
	for day := from.AddDate(0, 0, -32); day.Before(to.AddDate(0, 0, 32)); day = day.AddDate(0, 0, 1) {
		for i, slot := range h.request.Slots {
			original, ok := referenceSlotStart(h.request, slot, day)
			if !ok {
				continue
			}
			key := h.request.SlotID(i) + "/" + day.Format(time.DateOnly)
			start, moved := h.moved[key]
			if !moved {
				start = original
			}
			if start.Before(from) || !start.Before(to) {
				continue
			}
			result = append(result, calendariusmodels.Occurrence{
				Start: start, End: start.Add(time.Duration(slot.DurationMinutes) * time.Minute),
				HappeningID: happeningID, SlotID: h.request.SlotID(i), LocalDate: day.Format(time.DateOnly),
				OriginalStart: original, Cancelled: h.cancelled[key], Rescheduled: moved,
			})
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Start.Equal(result[j].Start) {
			return result[i].SlotID < result[j].SlotID
		}
		return result[i].Start.Before(result[j].Start)
	})
	return result, nil
}

func TestRunRecurringScheduleFacadeConformance(t *testing.T) {
	RunRecurringScheduleFacadeConformance(t, func(*testing.T) facade4calendarius.RecurringScheduleFacade {
		return newReferenceRecurringFacade()
	})
}

func newReferenceRecurringFacade() *referenceRecurringFacade {
	return &referenceRecurringFacade{happenings: map[string]*referenceRecurring{}}
}

func validateOccurrenceDate(localDate string) error {
	if _, err := time.Parse(time.DateOnly, localDate); err != nil {
		return calendariusmodels.ErrInvalidRecurringRequest
	}
	return nil
}

func TestRecurringScheduleErrorSentinelsAreDistinct(t *testing.T) {
	sentinels := []error{
		facade4calendarius.ErrRecurringHappeningNotFound,
		facade4calendarius.ErrRecurringHappeningClosed,
		facade4calendarius.ErrOccurrenceNotFound,
	}
	for i, sentinel := range sentinels {
		for j, other := range sentinels {
			if i != j && errors.Is(sentinel, other) {
				t.Fatalf("sentinels %d and %d overlap", i, j)
			}
		}
	}
}

func TestReferenceRecurringRejectsVersionOverflow(t *testing.T) {
	h := &referenceRecurring{
		applied: map[string]bool{},
		version: calendariusmodels.EventHappeningMaxSafeInteger,
	}
	expected := h.version
	err := h.apply("participants/overflow", calendariusmodels.RecurringMutationOptions{ExpectedVersion: &expected}, func() {
		t.Fatal("change must not run at version ceiling")
	})
	if !errors.Is(err, facade4calendarius.ErrEventHappeningVersionConflict) {
		t.Fatalf("apply at max safe version error = %v, want ErrEventHappeningVersionConflict", err)
	}
	if h.applied["participants/overflow"] {
		t.Fatal("refused overflow mutation must not record request ID")
	}
	if h.version != calendariusmodels.EventHappeningMaxSafeInteger {
		t.Fatalf("version = %d, want unchanged max safe integer", h.version)
	}
}
