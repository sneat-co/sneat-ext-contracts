package facade4calendariustest

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// recordingT is a conformanceT that records failures instead of failing the
// running test. It runs only the checks on the path only ("check" or
// "check/nested check").
type recordingT struct {
	only     string
	path     string
	failures *[]string
	names    *[]string // every top-level check, whether run or not
}

func newRecordingT(only string) *recordingT {
	return &recordingT{only: only, failures: new([]string), names: new([]string)}
}

func (t *recordingT) Helper() {}

func (t *recordingT) Errorf(format string, args ...any) {
	*t.failures = append(*t.failures, fmt.Sprintf(format, args...))
}

func (t *recordingT) Fatalf(format string, args ...any) {
	t.Errorf(format, args...)
	runtime.Goexit()
}

func (t *recordingT) Fatal(args ...any) { t.Fatalf("%s", fmt.Sprint(args...)) }

func (t *recordingT) Run(name string, check func(t conformanceT)) bool {
	path := t.path + name + "/"
	if t.path == "" {
		*t.names = append(*t.names, name)
	}
	if !strings.HasPrefix(t.only+"/", path) && !strings.HasPrefix(path, t.only+"/") {
		return true
	}
	before := len(*t.failures)
	var done sync.WaitGroup
	done.Go(func() {
		check(&recordingT{only: t.only, path: path, failures: t.failures, names: t.names})
	})
	done.Wait()
	return len(*t.failures) == before
}

// call identifies one call a suite made to its subject.
type call struct {
	method string
	index  int // counts every call, from 0
	nth    int // counts the calls of method, from 0
}

// fault replaces the outcome of a call. The result has the method's result
// type; nil stands for its zero value.
type fault func(c call, result any, err error) (any, error)

// probe counts the calls made to a subject and applies a fault to them, one
// at a time.
type probe struct {
	mu    sync.Mutex
	calls int
	nth   map[string]int
	fault fault
}

// next counts a call; p.mu must be held.
func (p *probe) next(method string) call {
	if p.nth == nil {
		p.nth = map[string]int{}
	}
	c := call{method: method, index: p.calls, nth: p.nth[method]}
	p.calls++
	p.nth[method]++
	return c
}

func probed[R any](p *probe, method string, result R, err error) (R, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.next(method)
	if p.fault == nil {
		return result, err
	}
	replaced, err := p.fault(c, result, err)
	if replaced == nil {
		var zero R
		return zero, err
	}
	return replaced.(R), err
}

func probedError(p *probe, method string, err error) error {
	_, err = probed(p, method, struct{}{}, err)
	return err
}

// probedEvents is an EventHappeningsFacade observed and broken by a probe.
type probedEvents struct {
	facade4calendarius.EventHappeningsFacade
	*probe
}

func (f probedEvents) CreateEventHappening(ctx context.Context, userID, spaceID string, request calendariusmodels.CreateEventHappeningRequest) (calendariusmodels.EventHappeningMutation, error) {
	result, err := f.EventHappeningsFacade.CreateEventHappening(ctx, userID, spaceID, request)
	return probed(f.probe, "Create", result, err)
}

func (f probedEvents) GetEventHappening(ctx context.Context, userID, spaceID, happeningID string) (calendariusmodels.EventHappening, error) {
	result, err := f.EventHappeningsFacade.GetEventHappening(ctx, userID, spaceID, happeningID)
	return probed(f.probe, "Get", result, err)
}

func (f probedEvents) UpdateEventHappening(ctx context.Context, userID, spaceID, happeningID string, request calendariusmodels.UpdateEventHappeningRequest) (calendariusmodels.EventHappeningMutation, error) {
	result, err := f.EventHappeningsFacade.UpdateEventHappening(ctx, userID, spaceID, happeningID, request)
	return probed(f.probe, "Update", result, err)
}

func (f probedEvents) ListEventHappenings(ctx context.Context, userID, spaceID string) ([]calendariusmodels.EventHappening, error) {
	result, err := f.EventHappeningsFacade.ListEventHappenings(ctx, userID, spaceID)
	return probed(f.probe, "List", result, err)
}

// probedHarness is a provider harness whose facade and observations are broken
// by a probe.
type probedHarness struct {
	*referenceProviderHarness
	*probe
}

func (h probedHarness) Facade() facade4calendarius.EventHappeningsFacade {
	return probedEvents{h.referenceProviderHarness.Facade(), h.probe}
}

func (h probedHarness) Observe(t *testing.T, spaceID string) EventHappeningsProviderObservation {
	t.Helper()
	observation, _ := probed(h.probe, "Observe", h.referenceProviderHarness.Observe(t, spaceID), nil)
	return observation
}

// probedRecurring is a RecurringScheduleFacade observed and broken by a probe.
type probedRecurring struct {
	facade4calendarius.RecurringScheduleFacade
	*probe
}

func (f probedRecurring) CreateRecurringHappening(ctx context.Context, userID, spaceID string, request calendariusmodels.CreateRecurringHappeningRequest) (calendariusmodels.RecurringHappeningMutation, error) {
	result, err := f.RecurringScheduleFacade.CreateRecurringHappening(ctx, userID, spaceID, request)
	return probed(f.probe, "Create", result, err)
}

func (f probedRecurring) ListActiveRecurring(ctx context.Context, kind string) ([]calendariusmodels.RecurringHappening, error) {
	result, err := f.RecurringScheduleFacade.ListActiveRecurring(ctx, kind)
	return probed(f.probe, "ListActive", result, err)
}

func (f probedRecurring) GetRecurring(ctx context.Context, spaceID, happeningID string) (calendariusmodels.RecurringHappening, error) {
	result, err := f.RecurringScheduleFacade.GetRecurring(ctx, spaceID, happeningID)
	return probed(f.probe, "Get", result, err)
}

func (f probedRecurring) SetExtensionData(ctx context.Context, spaceID, happeningID, extensionID string, data json.RawMessage) error {
	return probedError(f.probe, "SetExtensionData", f.RecurringScheduleFacade.SetExtensionData(ctx, spaceID, happeningID, extensionID, data))
}

func (f probedRecurring) ExpandOccurrences(ctx context.Context, spaceID, happeningID, timezone string, from, to time.Time) ([]calendariusmodels.Occurrence, error) {
	result, err := f.RecurringScheduleFacade.ExpandOccurrences(ctx, spaceID, happeningID, timezone, from, to)
	return probed(f.probe, "Expand", result, err)
}

func (f probedRecurring) CancelOccurrence(ctx context.Context, userID, spaceID, happeningID, slotID, localDate, reason, requestID string) error {
	return probedError(f.probe, "CancelOccurrence", f.RecurringScheduleFacade.CancelOccurrence(ctx, userID, spaceID, happeningID, slotID, localDate, reason, requestID))
}

func (f probedRecurring) RescheduleOccurrence(ctx context.Context, userID, spaceID, happeningID, slotID, localDate string, newStart time.Time, requestID string) error {
	return probedError(f.probe, "Reschedule", f.RecurringScheduleFacade.RescheduleOccurrence(ctx, userID, spaceID, happeningID, slotID, localDate, newStart, requestID))
}

func (f probedRecurring) RescheduleOccurrenceWithOptions(ctx context.Context, userID, spaceID, happeningID, slotID, localDate string, newStart time.Time, requestID string, options calendariusmodels.RecurringMutationOptions) error {
	return probedError(f.probe, "Reschedule", f.RecurringScheduleFacade.RescheduleOccurrenceWithOptions(ctx, userID, spaceID, happeningID, slotID, localDate, newStart, requestID, options))
}

func (f probedRecurring) SetParticipants(ctx context.Context, userID, spaceID, happeningID string, participants []string, requestID string) error {
	return probedError(f.probe, "SetParticipants", f.RecurringScheduleFacade.SetParticipants(ctx, userID, spaceID, happeningID, participants, requestID))
}

func (f probedRecurring) SetParticipantsWithOptions(ctx context.Context, userID, spaceID, happeningID string, participants []string, requestID string, options calendariusmodels.RecurringMutationOptions) error {
	return probedError(f.probe, "SetParticipants", f.RecurringScheduleFacade.SetParticipantsWithOptions(ctx, userID, spaceID, happeningID, participants, requestID, options))
}

func (f probedRecurring) CancelHappening(ctx context.Context, userID, spaceID, happeningID, reason, requestID string) error {
	return probedError(f.probe, "CancelHappening", f.RecurringScheduleFacade.CancelHappening(ctx, userID, spaceID, happeningID, reason, requestID))
}

// probedSlots is a SlotReservationsConformanceFacade observed and broken by a
// probe, which its second clock view shares.
type probedSlots struct {
	probedRecurring
	slots SlotReservationsConformanceFacade
}

func newProbedSlots(p *probe, slots SlotReservationsConformanceFacade) probedSlots {
	return probedSlots{probedRecurring{slots, p}, slots}
}

func (f probedSlots) ReserveSlot(ctx context.Context, userID, spaceID, happeningID, slotID, localDate string, reservation calendariusmodels.SlotReservation, hold time.Duration) (calendariusmodels.SlotReservationMutation, error) {
	result, err := f.slots.ReserveSlot(ctx, userID, spaceID, happeningID, slotID, localDate, reservation, hold)
	return probed(f.probe, "Reserve", result, err)
}

func (f probedSlots) ConfirmSlotReservation(ctx context.Context, userID, spaceID, happeningID, slotID, localDate string, holder coretypes.ItemRef, requestID, leaseID string) (calendariusmodels.SlotReservationMutation, error) {
	result, err := f.slots.ConfirmSlotReservation(ctx, userID, spaceID, happeningID, slotID, localDate, holder, requestID, leaseID)
	return probed(f.probe, "Confirm", result, err)
}

func (f probedSlots) ReleaseSlotReservation(ctx context.Context, userID, spaceID, happeningID, slotID, localDate string, holder coretypes.ItemRef, requestID, leaseID string) (calendariusmodels.SlotReleaseMutation, error) {
	result, err := f.slots.ReleaseSlotReservation(ctx, userID, spaceID, happeningID, slotID, localDate, holder, requestID, leaseID)
	return probed(f.probe, "Release", result, err)
}

func (f probedSlots) ListSlotReservations(ctx context.Context, spaceID string, query calendariusmodels.SlotReservationQuery) ([]calendariusmodels.OccurrenceSlotReservation, error) {
	result, err := f.slots.ListSlotReservations(ctx, spaceID, query)
	return probed(f.probe, "ListSlots", result, err)
}

func (f probedSlots) DeleteHappeningRecord(ctx context.Context, spaceID, happeningID string) error {
	return probedError(f.probe, "DeleteRecord", f.slots.DeleteHappeningRecord(ctx, spaceID, happeningID))
}

func (f probedSlots) SetContactDeleted(ctx context.Context, spaceID, contactID string, deleted bool) error {
	return probedError(f.probe, "SetContactDeleted", f.slots.SetContactDeleted(ctx, spaceID, contactID, deleted))
}

func (f probedSlots) AdvanceClock(d time.Duration) { f.slots.AdvanceClock(d) }

func (f probedSlots) SecondClock() SlotReservationsConformanceFacade {
	return newProbedSlots(f.probe, f.slots.SecondClock())
}

// suites are the conformance suites of this package, each run against its
// reference implementation seen through a probe.
var suites = map[string]func(t *testing.T, rec conformanceT, p *probe){
	"events": func(_ *testing.T, rec conformanceT, p *probe) {
		runEventHappeningsFacadeConformance(rec, func(conformanceT) facade4calendarius.EventHappeningsFacade {
			return probedEvents{newReferenceEventFacade(), p}
		})
	},
	"provider": func(t *testing.T, rec conformanceT, p *probe) {
		runEventHappeningsProviderConformance(rec, func(conformanceT) boundProviderHarness {
			return boundProviderHarness{probedHarness{newReferenceProviderHarness(), p}, t}
		})
	},
	"recurring": func(_ *testing.T, rec conformanceT, p *probe) {
		runRecurringScheduleFacadeConformance(rec, func(conformanceT) facade4calendarius.RecurringScheduleFacade {
			return probedRecurring{newReferenceRecurringFacade(), p}
		})
	},
	"slots": func(_ *testing.T, rec conformanceT, p *probe) {
		runSlotReservationsFacadeConformance(rec, func(conformanceT) SlotReservationsConformanceFacade {
			return newProbedSlots(p, newReferenceSlotReservations())
		})
	},
}

// runBroken runs one check of a suite with f applied to every call and returns
// the failures it reported and the number of calls it made.
func runBroken(t *testing.T, suite, check string, f fault) (failures []string, calls int) {
	t.Helper()
	rec, p := newRecordingT(check), &probe{fault: f}
	suites[suite](t, rec, p)
	return *rec.failures, p.calls
}

// corrupted returns a copy of a result with the value at path changed. A path
// is a dotted list of field names and element indexes. It may end with "zero"
// (the zero value), "dropped" (a slice without its first element), "reversed",
// or, for a string, "=value". The original, which may alias the subject's
// state, is left alone.
func corrupted(result any, path string) any {
	path, value, set := strings.Cut(path, "=")
	change := changed
	if set {
		change = func(v reflect.Value) reflect.Value { return reflect.ValueOf(value).Convert(v.Type()) }
	}
	return corruptedAt(reflect.ValueOf(result), strings.FieldsFunc(path, func(r rune) bool { return r == '.' }), change).Interface()
}

func corruptedAt(v reflect.Value, path []string, change func(reflect.Value) reflect.Value) reflect.Value {
	if len(path) == 0 {
		return change(v)
	}
	switch path[0] {
	case "zero":
		return reflect.Zero(v.Type())
	case "dropped":
		return v.Slice(1, v.Len())
	case "reversed":
		list := reflect.AppendSlice(reflect.MakeSlice(v.Type(), 0, v.Len()), v)
		for i, swap := 0, reflect.Swapper(list.Interface()); i < v.Len()/2; i++ {
			swap(i, v.Len()-1-i)
		}
		return list
	}
	switch v.Kind() {
	case reflect.Pointer:
		p := reflect.New(v.Type().Elem())
		p.Elem().Set(corruptedAt(v.Elem(), path, change))
		return p
	case reflect.Slice:
		i, err := strconv.Atoi(path[0])
		if err != nil {
			panic(err)
		}
		list := reflect.AppendSlice(reflect.MakeSlice(v.Type(), 0, v.Len()), v)
		list.Index(i).Set(corruptedAt(v.Index(i), path[1:], change))
		return list
	default:
		c := reflect.New(v.Type()).Elem()
		c.Set(v)
		c.FieldByName(path[0]).Set(corruptedAt(v.FieldByName(path[0]), path[1:], change))
		return c
	}
}

// changed returns a value of v's type that differs from v.
func changed(v reflect.Value) reflect.Value {
	if t, ok := v.Interface().(time.Time); ok {
		return reflect.ValueOf(t.Add(time.Hour))
	}
	c := reflect.New(v.Type()).Elem()
	switch v.Kind() {
	case reflect.String:
		c.SetString(v.String() + "x")
	case reflect.Bool:
		c.SetBool(!v.Bool())
	case reflect.Int, reflect.Int64:
		c.SetInt(v.Int() + 1)
	case reflect.Pointer:
		if v.IsNil() {
			c.Set(reflect.New(v.Type().Elem()))
		}
	case reflect.Slice:
		if v.Len() == 0 {
			c.Set(reflect.MakeSlice(v.Type(), 1, 1))
		}
	}
	return c
}
