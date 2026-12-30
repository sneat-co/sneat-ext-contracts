package facade4calendarius

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

// RecurringHappeningsFacade exposes recurring calendar behavior without
// leaking Calendarius DBOs, slot schemas or recurrence implementation types.
type RecurringHappeningsFacade interface {
	// ListActiveRecurring lists active recurring happenings of a kind across
	// every Space (trusted host use only).
	ListActiveRecurring(ctx context.Context, kind string) ([]calendariusmodels.RecurringHappening, error)
	GetRecurring(ctx context.Context, spaceID, happeningID string) (calendariusmodels.RecurringHappening, error)
	// SetExtensionData replaces the extensionID blob of a Happening and
	// changes no calendar field. The acting user comes from ctx. Validation
	// failures wrap calendariusmodels.ErrInvalidRecurringRequest and are
	// returned before anything is read or authorized: a malformed spaceID
	// (calendariusmodels.ValidateRecurringSpaceID) or happeningID
	// (calendariusmodels.ValidateRecurringHappeningID), a blank extensionID,
	// or data that is not a JSON object
	// (calendariusmodels.ValidateRecurringExtensionData: an array, string,
	// number, boolean or null is refused). GetRecurring returns the same
	// JSON value, except that numbers are IEEE-754 doubles: an integer
	// beyond ±2^53 (e.g. 9007199254740993) or a decimal with more than 15
	// significant digits may read back rounded, so store such values as
	// strings. A provider may refuse an extensionID it reserves with an
	// error of its own.
	SetExtensionData(ctx context.Context, spaceID, happeningID, extensionID string, data json.RawMessage) error
	// ExpandOccurrences returns the occurrences whose effective start is in
	// [from, to), ordered by effective start then slot ID. Each slot is
	// expanded in its own stored IANA time zone; timezone is only a fallback
	// for legacy slots without one (empty = UTC). An invalid stored or
	// fallback zone is an error, never a silent UTC. Per-date adjustments are
	// honoured: cancelled occurrences are returned with Cancelled=true, and
	// rescheduled ones carry their exact moved Start/End with Rescheduled=true,
	// regardless of distance from their OriginalStart. They are returned once,
	// with the original LocalDate, when their moved start is in the range.
	// Wall-clock times are kept across DST changes; a time in a DST gap moves
	// forward and an ambiguous time takes the earlier instant
	// (calendariusmodels.ResolveLocalTime).
	ExpandOccurrences(ctx context.Context, spaceID, happeningID, timezone string, from, to time.Time) ([]calendariusmodels.Occurrence, error)
}

var (
	// ErrRecurringHappeningNotFound is returned when a mutation targets a
	// Happening (or slot) that does not exist or is not recurring.
	ErrRecurringHappeningNotFound = errors.New("recurring happening not found")
	// ErrRecurringHappeningClosed is returned when an occurrence mutation
	// targets a cancelled or deleted recurring Happening.
	ErrRecurringHappeningClosed = errors.New("recurring happening is closed")
	// ErrOccurrenceNotFound is returned when the (slot, local date) pair is
	// not an occurrence produced by the recurrence rule.
	ErrOccurrenceNotFound = errors.New("occurrence not found")
)

// RecurringScheduleFacade creates and mutates recurring weekly Happenings
// (group/personal schedules, availability windows). It embeds the read side.
//
// userID is the acting principal; providers authorize it against spaceID
// before revealing or mutating anything (facade.ErrUnauthorized-compatible
// errors are mapped to ErrEventHappeningUnauthorized); a blank userID is
// such an error, never a panic. Validation failures wrap
// calendariusmodels.ErrInvalidRecurringRequest, including a malformed spaceID
// (calendariusmodels.ValidateRecurringSpaceID).
//
// Idempotency: CreateRecurringHappening derives the Happening ID from
// (spaceID, RequestID) and stores the payload fingerprint, so a replay returns
// Disposition=reused and a different payload returns ErrRequestIDConflict.
// For CancelOccurrence/RescheduleOccurrence providers record the applied
// request IDs per occurrence, and for SetParticipants per Happening (at least
// the last calendariusmodels.RecurringRequestIDHistoryMin): a request whose
// ID was already applied there is a no-op, even after later requests, so a
// late retry never undoes a newer change. CancelHappening is terminal; a
// replay is a no-op.
//
// Versioning: every applied CancelOccurrence, RescheduleOccurrence and
// SetParticipants (with or without options) increments
// RecurringHappening.Version by exactly 1, in the transaction that writes the
// change, even when the resulting adjustment or participant list equals the
// stored one. A replayed requestID and a refused call never move it. This is
// what makes calendariusmodels.RecurringMutationOptions.ExpectedVersion a
// barrier: once any mutation based on a Version is applied, a delayed one that
// expects the same Version is refused. Version belongs to the whole Happening,
// so a mutation of another occurrence moves it too.
type RecurringScheduleFacade interface {
	RecurringHappeningsFacade

	CreateRecurringHappening(
		ctx context.Context,
		userID, spaceID string,
		request calendariusmodels.CreateRecurringHappeningRequest,
	) (calendariusmodels.RecurringHappeningMutation, error)

	// CancelOccurrence cancels one occurrence identified by its ORIGINAL local
	// date in the slot's time zone. A rescheduled occurrence remains at its
	// moved time and is marked cancelled there.
	CancelOccurrence(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate, reason, requestID string,
	) error

	// RescheduleOccurrence moves one occurrence (identified by its original
	// local date) to newStart, keeping its duration. There is no limit on the
	// distance from the original start. Rescheduling a cancelled occurrence
	// reinstates it at the new time. newStart must be a nonzero whole local
	// minute in the slot's zone, in years 0001..9999. The later instant of an
	// ambiguous fall-back start is rejected with ErrInvalidRecurringRequest
	// (calendariusmodels.ValidateOccurrenceStart). The end is the resolved
	// start plus the occurrence's elapsed duration, including through a fold.
	// It must also be a whole local minute in years 0001..9999
	// (calendariusmodels.ValidateOccurrenceEnd).
	RescheduleOccurrence(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		newStart time.Time,
		requestID string,
	) error

	// RescheduleOccurrenceWithOptions is RescheduleOccurrence under options;
	// the zero options make the two the same call, and they share the
	// occurrence's request IDs. Malformed options wrap
	// calendariusmodels.ErrInvalidRecurringRequest. The order of the checks is
	// part of the contract: a requestID already applied to the occurrence is a
	// successful no-op whatever ExpectedVersion says; only then a Version
	// other than ExpectedVersion returns ErrEventHappeningVersionConflict,
	// which changes nothing and does not record requestID.
	RescheduleOccurrenceWithOptions(
		ctx context.Context,
		userID, spaceID, happeningID, slotID, localDate string,
		newStart time.Time,
		requestID string,
		options calendariusmodels.RecurringMutationOptions,
	) error

	// SetParticipants replaces the participant ID list.
	SetParticipants(
		ctx context.Context,
		userID, spaceID, happeningID string,
		participants []string,
		requestID string,
	) error

	// SetParticipantsWithOptions is SetParticipants under options, with the
	// rules of RescheduleOccurrenceWithOptions; the request IDs it checks
	// first are the Happening's.
	SetParticipantsWithOptions(
		ctx context.Context,
		userID, spaceID, happeningID string,
		participants []string,
		requestID string,
		options calendariusmodels.RecurringMutationOptions,
	) error

	// CancelHappening cancels the whole recurring Happening; already
	// cancelled is a no-op.
	CancelHappening(
		ctx context.Context,
		userID, spaceID, happeningID, reason, requestID string,
	) error
}
