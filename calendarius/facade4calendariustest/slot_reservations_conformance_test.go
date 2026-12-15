package facade4calendariustest

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// referenceOccurrence identifies an occurrence's reservations; it lives at
// day level, independent of the Happening.
type referenceOccurrence struct{ spaceID, happeningID, slotID, localDate string }

// referenceRelease is a remembered release. A struct key, never a joined
// string: a holder and a request ID could otherwise spell another pair.
type referenceRelease struct {
	occurrence referenceOccurrence
	holder     coretypes.ItemRef
	requestID  string
}

// referenceSlotReservations is a minimal in-memory provider proving the
// reservation conformance suite is satisfiable.
type referenceSlotReservations struct {
	*referenceRecurringFacade
	reserved map[referenceOccurrence][]calendariusmodels.SlotReservation
	released map[referenceRelease]bool
}

var _ SlotReservationsConformanceFacade = (*referenceSlotReservations)(nil)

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

func (f *referenceSlotReservations) ReserveSlot(_ context.Context, userID, spaceID, happeningID, slotID, localDate string, reservation calendariusmodels.SlotReservation) (calendariusmodels.SlotReservationMutation, error) {
	var none calendariusmodels.SlotReservationMutation
	if err := f.validateWrite(userID, spaceID, happeningID, slotID, localDate); err != nil {
		return none, err
	}
	if err := reservation.Validate(); err != nil {
		return none, err
	}
	if err := f.authorize(userID, spaceID); err != nil {
		return none, err
	}
	if err := validateOccurrenceDate(localDate); err != nil {
		return none, err
	}
	// Replay and released identities come from what is stored, before the
	// Happening's state or the current schedule is consulted.
	key := referenceOccurrence{spaceID, happeningID, slotID, localDate}
	for _, existing := range f.reserved[key] {
		if existing.Holder == reservation.Holder && existing.RequestID == reservation.RequestID {
			if existing.SameHold(reservation) {
				return calendariusmodels.SlotReservationMutation{Disposition: calendariusmodels.SlotReservationReplayed}, nil
			}
			return none, facade4calendarius.ErrRequestIDConflict
		}
	}
	if f.released[referenceRelease{key, reservation.Holder, reservation.RequestID}] {
		return calendariusmodels.SlotReservationMutation{Disposition: calendariusmodels.SlotReservationReleased}, nil
	}
	if h := f.happenings[happeningID]; h == nil || h.spaceID != spaceID {
		return none, facade4calendarius.ErrRecurringHappeningNotFound
	} else if !h.active {
		return none, facade4calendarius.ErrRecurringHappeningClosed
	}
	h, _, err := f.occurrence(userID, spaceID, happeningID, slotID, localDate, reservation.RequestID)
	if err != nil {
		return none, err
	}
	loc, _ := calendariusmodels.LoadRecurringTimeZone(h.request.TimeZone)
	if err = reservation.ValidateLocalDay(localDate, loc); err != nil {
		return none, err
	}
	if h.cancelled[slotID+"/"+localDate] {
		return none, facade4calendarius.ErrOccurrenceCancelled
	}
	if !slices.Contains(ConformanceReservationContactIDs, reservation.Resource.ItemID) {
		return none, calendariusmodels.ErrInvalidRecurringRequest // missing or deleted contact
	}
	onDay := 0
	for occurrence, list := range f.reserved {
		if occurrence.spaceID == spaceID && occurrence.localDate == localDate {
			onDay += len(list)
		}
	}
	if onDay >= calendariusmodels.SlotReservationsPerDayMax {
		return none, facade4calendarius.ErrDayReservationCapacity
	}
	// The reference checks every stored reservation, a superset of the five
	// day records a provider must check.
	for occurrence, list := range f.reserved {
		for _, existing := range list {
			if occurrence.spaceID == spaceID && reservation.Conflicts(existing) {
				return none, facade4calendarius.ErrSlotTaken
			}
		}
	}
	reservation.StartsAt = reservation.StartsAt.UTC()
	f.reserved[key] = append(f.reserved[key], reservation)
	slices.SortFunc(f.reserved[key], calendariusmodels.CompareSlotReservations)
	return calendariusmodels.SlotReservationMutation{Disposition: calendariusmodels.SlotReservationAcquired}, nil
}

func (f *referenceSlotReservations) ReleaseSlotReservation(_ context.Context, userID, spaceID, happeningID, slotID, localDate string, holder coretypes.ItemRef, requestID string) (calendariusmodels.SlotReleaseMutation, error) {
	var none calendariusmodels.SlotReleaseMutation
	if err := f.validateWrite(userID, spaceID, happeningID, slotID, localDate); err != nil {
		return none, err
	}
	if err := f.authorize(userID, spaceID); err != nil {
		return none, err
	}
	if err := calendariusmodels.ValidateSlotReservationHolder(holder); err != nil {
		return none, err
	}
	if err := calendariusmodels.ValidateSlotReservationRequestID(requestID); err != nil {
		return none, err
	}
	if err := validateOccurrenceDate(localDate); err != nil {
		return none, err
	}
	key := referenceOccurrence{spaceID, happeningID, slotID, localDate}
	release := referenceRelease{key, holder, requestID}
	disposition := calendariusmodels.SlotReleaseFenced
	kept := f.reserved[key][:0]
	for _, existing := range f.reserved[key] {
		if existing.Holder == holder && existing.RequestID == requestID {
			disposition = calendariusmodels.SlotReleaseRemoved
			continue
		}
		kept = append(kept, existing)
	}
	if f.reserved[key] = kept; len(kept) == 0 {
		delete(f.reserved, key)
	}
	if disposition == calendariusmodels.SlotReleaseFenced && !f.released[release] && !f.takesNewHolds(userID, spaceID, happeningID, slotID, localDate, requestID) {
		return calendariusmodels.SlotReleaseMutation{Disposition: calendariusmodels.SlotReleaseAbsent}, nil
	}
	f.released[release] = true
	return calendariusmodels.SlotReleaseMutation{Disposition: disposition}, nil
}

// takesNewHolds reports whether ReserveSlot's step 3 could store a new hold
// on the occurrence now: an open Happening, a current, uncancelled
// occurrence and a day below SlotReservationsPerDayMax.
func (f *referenceSlotReservations) takesNewHolds(userID, spaceID, happeningID, slotID, localDate, requestID string) bool {
	h, _, err := f.occurrence(userID, spaceID, happeningID, slotID, localDate, requestID)
	if err != nil || h.cancelled[slotID+"/"+localDate] {
		return false
	}
	onDay := 0
	for occurrence, list := range f.reserved {
		if occurrence.spaceID == spaceID && occurrence.localDate == localDate {
			onDay += len(list)
		}
	}
	return onDay < calendariusmodels.SlotReservationsPerDayMax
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
			if occurrence.spaceID == spaceID && query.Matches(occurrence.happeningID, r) {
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

func TestRunSlotReservationsFacadeConformance(t *testing.T) {
	RunSlotReservationsFacadeConformance(t, func(*testing.T) SlotReservationsConformanceFacade {
		return &referenceSlotReservations{
			referenceRecurringFacade: newReferenceRecurringFacade(),
			reserved:                 map[referenceOccurrence][]calendariusmodels.SlotReservation{},
			released:                 map[referenceRelease]bool{},
		}
	})
}
