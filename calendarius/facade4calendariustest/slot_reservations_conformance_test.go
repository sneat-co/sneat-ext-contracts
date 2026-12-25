package facade4calendariustest

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// referenceOccurrence identifies an occurrence's reservations; it lives at
// day level, independent of the Happening.
type referenceOccurrence struct{ spaceID, happeningID, slotID, localDate string }

// referenceReservationStore is the storage that every clock view of a
// reference provider shares.
type referenceReservationStore struct {
	reserved map[referenceOccurrence][]calendariusmodels.SlotReservation
	// deleted are the seeded contacts SetContactDeleted deleted, by Space
	// and contact ID.
	deleted map[string]bool
}

// referenceSlotReservations is a minimal in-memory provider proving the
// reservation conformance suite is satisfiable. Its clock stands still until
// AdvanceClock moves it.
type referenceSlotReservations struct {
	*referenceRecurringFacade
	*referenceReservationStore
	now time.Time
}

var _ SlotReservationsConformanceFacade = (*referenceSlotReservations)(nil)

func (f *referenceSlotReservations) AdvanceClock(d time.Duration) {
	f.now = f.now.Add(d)
}

func (f *referenceSlotReservations) SecondClock() SlotReservationsConformanceFacade {
	view := *f
	return &view
}

func (f *referenceSlotReservations) validateWrite(userID, spaceID, happeningID, slotID, localDate string) error {
	if strings.TrimSpace(userID) == "" {
		return facade4calendarius.ErrEventHappeningUnauthorized
	}
	if err := calendariusmodels.ValidateRecurringSpaceID(spaceID); err != nil {
		return err
	}
	if err := calendariusmodels.ValidateRecurringHappeningID(happeningID); err != nil {
		return err
	}
	if slotID == "" || localDate == "" {
		return calendariusmodels.ErrInvalidRecurringRequest
	}
	return nil
}

// validatePair validates and authorizes a confirm or release of (holder,
// requestID, leaseID).
func (f *referenceSlotReservations) validatePair(userID, spaceID, happeningID, slotID, localDate string, holder coretypes.ItemRef, requestID, leaseID string) error {
	if err := f.validateWrite(userID, spaceID, happeningID, slotID, localDate); err != nil {
		return err
	}
	if err := f.authorize(userID, spaceID); err != nil {
		return err
	}
	if err := calendariusmodels.ValidateSlotReservationHolder(holder); err != nil {
		return err
	}
	if err := calendariusmodels.ValidateSlotReservationRequestID(requestID); err != nil {
		return err
	}
	if err := calendariusmodels.ValidateSlotReservationLeaseID(leaseID); err != nil {
		return err
	}
	return validateOccurrenceDate(localDate)
}

// find returns the index of the pair stored on key, live or expired, or -1.
func (f *referenceSlotReservations) find(key referenceOccurrence, holder coretypes.ItemRef, requestID string) int {
	return slices.IndexFunc(f.reserved[key], func(r calendariusmodels.SlotReservation) bool {
		return r.Holder == holder && r.RequestID == requestID
	})
}

// remove deletes the stored reservations of key that drop reports.
func (f *referenceSlotReservations) remove(key referenceOccurrence, drop func(calendariusmodels.SlotReservation) bool) {
	if list := slices.DeleteFunc(f.reserved[key], drop); len(list) == 0 {
		delete(f.reserved, key)
	} else {
		f.reserved[key] = list
	}
}

// pruneDay removes the expired leases of the Space's local date, as a
// provider's write to that day record does.
func (f *referenceSlotReservations) pruneDay(spaceID, localDate string) {
	for key := range f.reserved {
		if key.spaceID == spaceID && key.localDate == localDate {
			f.remove(key, func(r calendariusmodels.SlotReservation) bool { return !r.LiveAt(f.now) })
		}
	}
}

// checkEligible applies the checks of ReserveSlot's step 2 that concern the
// occurrence and contact (not capacity or conflicts) to r on key.
func (f *referenceSlotReservations) checkEligible(userID string, key referenceOccurrence, r calendariusmodels.SlotReservation) error {
	if h := f.happenings[key.happeningID]; h == nil || h.spaceID != key.spaceID {
		return facade4calendarius.ErrRecurringHappeningNotFound
	} else if !h.active {
		return facade4calendarius.ErrRecurringHappeningClosed
	}
	h, _, err := f.occurrence(userID, key.spaceID, key.happeningID, key.slotID, key.localDate, r.RequestID)
	if err != nil {
		return err
	}
	loc, _ := calendariusmodels.LoadRecurringTimeZone(h.request.TimeZone)
	if err = r.ValidateLocalDay(key.localDate, loc); err != nil {
		return err
	}
	if h.cancelled[key.slotID+"/"+key.localDate] {
		return facade4calendarius.ErrOccurrenceCancelled
	}
	if !slices.Contains(ConformanceReservationContactIDs, r.Resource.ItemID) || f.deleted[key.spaceID+"/"+r.Resource.ItemID] {
		return calendariusmodels.ErrInvalidRecurringRequest // missing or deleted contact
	}
	return nil
}

// checkNewHold applies ReserveSlot's step 2 to r on key, ignoring the
// stored hold of r's own pair.
func (f *referenceSlotReservations) checkNewHold(userID string, key referenceOccurrence, r calendariusmodels.SlotReservation) error {
	if err := f.checkEligible(userID, key, r); err != nil {
		return err
	}
	onDay := 0
	self := func(occurrence referenceOccurrence, existing calendariusmodels.SlotReservation) bool {
		return occurrence == key && existing.Holder == r.Holder && existing.RequestID == r.RequestID
	}
	for occurrence, list := range f.reserved {
		for _, existing := range list {
			if occurrence.spaceID == key.spaceID && occurrence.localDate == key.localDate && existing.LiveAt(f.now) && !self(occurrence, existing) {
				onDay++
			}
		}
	}
	if onDay >= calendariusmodels.SlotReservationsPerDayMax {
		return facade4calendarius.ErrDayReservationCapacity
	}
	// The reference checks every stored live reservation, a superset of the
	// five day records a provider must check.
	for occurrence, list := range f.reserved {
		for _, existing := range list {
			if occurrence.spaceID == key.spaceID && existing.LiveAt(f.now) && r.Conflicts(existing) {
				return facade4calendarius.ErrSlotTaken
			}
		}
	}
	return nil
}

// store puts r on key in place of its pair's stored hold, if any, after
// pruning the day and removing every expired lease that conflicts with r.
func (f *referenceSlotReservations) store(key referenceOccurrence, r calendariusmodels.SlotReservation) {
	f.remove(key, func(existing calendariusmodels.SlotReservation) bool {
		return existing.Holder == r.Holder && existing.RequestID == r.RequestID
	})
	f.pruneDay(key.spaceID, key.localDate)
	for occurrence := range f.reserved {
		if occurrence.spaceID == key.spaceID {
			f.remove(occurrence, func(existing calendariusmodels.SlotReservation) bool {
				return !existing.LiveAt(f.now) && r.Conflicts(existing)
			})
		}
	}
	r.StartsAt = r.StartsAt.UTC()
	f.reserved[key] = append(f.reserved[key], r)
	slices.SortFunc(f.reserved[key], calendariusmodels.CompareSlotReservations)
}

func (f *referenceSlotReservations) ReserveSlot(_ context.Context, userID, spaceID, happeningID, slotID, localDate string, reservation calendariusmodels.SlotReservation, hold time.Duration) (calendariusmodels.SlotReservationMutation, error) {
	var none calendariusmodels.SlotReservationMutation
	if err := f.validateWrite(userID, spaceID, happeningID, slotID, localDate); err != nil {
		return none, err
	}
	if err := reservation.Validate(); err != nil {
		return none, err
	}
	if err := calendariusmodels.ValidateSlotReservationHold(hold); err != nil {
		return none, err
	}
	if err := f.authorize(userID, spaceID); err != nil {
		return none, err
	}
	if err := validateOccurrenceDate(localDate); err != nil {
		return none, err
	}
	// A live hold of the pair answers from what is stored, before the
	// Happening's state or the current schedule is consulted.
	key := referenceOccurrence{spaceID, happeningID, slotID, localDate}
	if i := f.find(key, reservation.Holder, reservation.RequestID); i >= 0 && f.reserved[key][i].LiveAt(f.now) {
		if stored := f.reserved[key][i]; stored.SameHold(reservation) {
			return calendariusmodels.SlotReservationMutation{Disposition: calendariusmodels.SlotReservationReplayed, Reservation: stored}, nil
		}
		return none, facade4calendarius.ErrRequestIDConflict
	}
	if err := f.checkNewHold(userID, key, reservation); err != nil {
		return none, err
	}
	reservation.ExpiresAt = calendariusmodels.SlotReservationExpiresAt(f.now, hold)
	reservation.LeaseID = rand.Text() // 130 random bits, unguessable
	reservation.StartsAt = reservation.StartsAt.UTC()
	f.store(key, reservation)
	return calendariusmodels.SlotReservationMutation{Disposition: calendariusmodels.SlotReservationAcquired, Reservation: reservation}, nil
}

func (f *referenceSlotReservations) ConfirmSlotReservation(_ context.Context, userID, spaceID, happeningID, slotID, localDate string, holder coretypes.ItemRef, requestID, leaseID string) (calendariusmodels.SlotReservationMutation, error) {
	var none calendariusmodels.SlotReservationMutation
	if err := f.validatePair(userID, spaceID, happeningID, slotID, localDate, holder, requestID, leaseID); err != nil {
		return none, err
	}
	key := referenceOccurrence{spaceID, happeningID, slotID, localDate}
	i := f.find(key, holder, requestID)
	if i < 0 || f.reserved[key][i].LeaseID != leaseID {
		return none, fmt.Errorf("%w: nothing held under the pair and lease", facade4calendarius.ErrSlotReservationExpired)
	}
	stored := f.reserved[key][i]
	if stored.Confirmed() {
		return calendariusmodels.SlotReservationMutation{Disposition: calendariusmodels.SlotReservationReplayed, Reservation: stored}, nil
	}
	refuse := func(sentinel, cause error) (calendariusmodels.SlotReservationMutation, error) {
		f.remove(key, func(r calendariusmodels.SlotReservation) bool { return r.LeaseID == leaseID })
		f.pruneDay(spaceID, localDate)
		return none, fmt.Errorf("%w: %v", sentinel, cause)
	}
	if stored.LiveAt(f.now) {
		if err := f.checkEligible(userID, key, stored); err != nil {
			return refuse(facade4calendarius.ErrSlotReservationVoided, err)
		}
	} else if err := f.checkNewHold(userID, key, stored); err != nil {
		return refuse(facade4calendarius.ErrSlotReservationExpired, err)
	}
	stored.ExpiresAt = time.Time{}
	f.store(key, stored)
	return calendariusmodels.SlotReservationMutation{Disposition: calendariusmodels.SlotReservationConfirmed, Reservation: stored}, nil
}

func (f *referenceSlotReservations) ReleaseSlotReservation(_ context.Context, userID, spaceID, happeningID, slotID, localDate string, holder coretypes.ItemRef, requestID, leaseID string) (calendariusmodels.SlotReleaseMutation, error) {
	if err := f.validatePair(userID, spaceID, happeningID, slotID, localDate, holder, requestID, leaseID); err != nil {
		return calendariusmodels.SlotReleaseMutation{}, err
	}
	key := referenceOccurrence{spaceID, happeningID, slotID, localDate}
	if i := f.find(key, holder, requestID); i < 0 || f.reserved[key][i].LeaseID != leaseID {
		return calendariusmodels.SlotReleaseMutation{Disposition: calendariusmodels.SlotReleaseAbsent}, nil
	}
	f.remove(key, func(r calendariusmodels.SlotReservation) bool { return r.LeaseID == leaseID })
	f.pruneDay(spaceID, localDate)
	return calendariusmodels.SlotReleaseMutation{Disposition: calendariusmodels.SlotReleaseRemoved}, nil
}

func (f *referenceSlotReservations) ListSlotReservations(_ context.Context, spaceID string, query calendariusmodels.SlotReservationQuery) ([]calendariusmodels.OccurrenceSlotReservation, error) {
	if err := calendariusmodels.ValidateRecurringSpaceID(spaceID); err != nil {
		return nil, err
	}
	if err := query.Validate(); err != nil {
		return nil, err
	}
	var result []calendariusmodels.OccurrenceSlotReservation
	for occurrence, list := range f.reserved {
		for _, r := range list {
			if occurrence.spaceID == spaceID && r.LiveAt(f.now) && query.Matches(occurrence.happeningID, r) {
				result = append(result, calendariusmodels.OccurrenceSlotReservation{
					HappeningID: occurrence.happeningID, SlotID: occurrence.slotID, LocalDate: occurrence.localDate, Reservation: r,
				})
			}
		}
	}
	slices.SortFunc(result, calendariusmodels.CompareOccurrenceSlotReservations)
	return result, nil
}

func (f *referenceSlotReservations) DeleteHappeningRecord(_ context.Context, spaceID, happeningID string) error {
	if h := f.happenings[happeningID]; h != nil && h.spaceID == spaceID {
		delete(f.happenings, happeningID)
	}
	return nil
}

func (f *referenceSlotReservations) SetContactDeleted(_ context.Context, spaceID, contactID string, deleted bool) error {
	f.deleted[spaceID+"/"+contactID] = deleted
	return nil
}

func TestRunSlotReservationsFacadeConformance(t *testing.T) {
	RunSlotReservationsFacadeConformance(t, func(*testing.T) SlotReservationsConformanceFacade {
		return newReferenceSlotReservations()
	})
}

func newReferenceSlotReservations() *referenceSlotReservations {
	return &referenceSlotReservations{
		referenceRecurringFacade: newReferenceRecurringFacade(),
		referenceReservationStore: &referenceReservationStore{
			reserved: map[referenceOccurrence][]calendariusmodels.SlotReservation{},
			deleted:  map[string]bool{},
		},
		// Sub-microsecond digits: ExpiresAt is truncated to the stored
		// precision.
		now: time.Date(2026, time.October, 1, 9, 0, 0, 123456789, time.UTC),
	}
}
