package calendariusmodels

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sneat-co/sneat-go-core/coretypes"
)

// WeekdayCode is the two-letter Calendarius weekday code used by weekly slots.
type WeekdayCode string

const (
	Monday    WeekdayCode = "mo"
	Tuesday   WeekdayCode = "tu"
	Wednesday WeekdayCode = "we"
	Thursday  WeekdayCode = "th"
	Friday    WeekdayCode = "fr"
	Saturday  WeekdayCode = "sa"
	Sunday    WeekdayCode = "su"
)

// GoWeekday maps the code to time.Weekday; ok is false for an unknown code.
func (v WeekdayCode) GoWeekday() (weekday time.Weekday, ok bool) {
	switch v {
	case Monday:
		return time.Monday, true
	case Tuesday:
		return time.Tuesday, true
	case Wednesday:
		return time.Wednesday, true
	case Thursday:
		return time.Thursday, true
	case Friday:
		return time.Friday, true
	case Saturday:
		return time.Saturday, true
	case Sunday:
		return time.Sunday, true
	}
	return 0, false
}

// Recurring Happening kinds accepted by CreateRecurringHappening. They are the
// Calendarius HappeningKind values that make sense for a weekly schedule.
const (
	RecurringKindActivity     = "activity"
	RecurringKindAppointment  = "appointment"
	RecurringKindTask         = "task"
	RecurringKindAvailability = "availability"
)

// Limits of the recurring-schedule contract (UTF-8 byte limits).
const (
	RecurringRequestIDMaxBytes     = 200
	RecurringTitleMaxBytes         = 100
	RecurringReasonMaxBytes        = 10000
	RecurringSlotsMax              = 50
	RecurringParticipantsMax       = 100
	RecurringParticipantIDMaxBytes = 200
	RecurringSlotIDMaxBytes        = 50
	// RecurringDurationMaxMinutes bounds one occurrence (or availability
	// window) to a single day.
	RecurringDurationMaxMinutes = 24 * 60
	// OccurrenceRescheduleMaxShift was the historical cap on reschedule distance.
	//
	// Deprecated: Rescheduling and expansion no longer impose a shift limit.
	OccurrenceRescheduleMaxShift = 31 * 24 * time.Hour
	// RecurringRequestIDHistoryMin is how many applied request IDs a provider
	// keeps per occurrence (and per Happening for SetParticipants), at least.
	RecurringRequestIDHistoryMin = 20
)

// ErrInvalidRecurringRequest is wrapped by every request validation failure.
var ErrInvalidRecurringRequest = errors.New("invalid recurring happening request")

func invalidRecurring(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRecurringRequest, fmt.Sprintf(format, args...))
}

// RecurringWeeklySlot is one weekly slot: every listed weekday at Start local
// wall-clock time (in the happening TimeZone) for DurationMinutes.
//
// ID is optional. When empty the provider assigns strconv.Itoa(slot index), so
// a consumer that addresses slots by index can derive the slot ID itself.
type RecurringWeeklySlot struct {
	ID              string
	Weekdays        []WeekdayCode
	Start           string // HH:MM, 24-hour
	DurationMinutes int
}

// CreateRecurringHappeningRequest creates one recurring weekly Happening.
// RequestID is the idempotency key: a replay with an identical payload returns
// the originally created Happening; another payload under the same RequestID
// in the same Space returns ErrRequestIDConflict. The scope is (Space,
// RequestID), not the principal: any authorized principal replaying the same
// request in the Space gets the same Happening.
type CreateRecurringHappeningRequest struct {
	RequestID string
	Kind      string
	Title     string
	// TimeZone is the IANA TZDB name every slot's wall-clock time is in.
	TimeZone string
	// StartDate (YYYY-MM-DD, local) is the first eligible occurrence date.
	StartDate string
	Slots     []RecurringWeeklySlot
	// Participants are opaque consumer principal IDs (contact or user IDs).
	Participants []string
	// Extensions are extension-owned JSON objects stored on the Happening.
	Extensions map[string]json.RawMessage
}

// SlotID returns the effective ID of the slot at index i.
func (v CreateRecurringHappeningRequest) SlotID(i int) string {
	if id := v.Slots[i].ID; id != "" {
		return id
	}
	return fmt.Sprintf("%d", i)
}

// Validate rejects malformed, unbounded or ambiguous input. Every error wraps
// ErrInvalidRecurringRequest.
func (v CreateRecurringHappeningRequest) Validate() error {
	if err := ValidateRecurringRequestID(v.RequestID); err != nil {
		return err
	}
	switch v.Kind {
	case RecurringKindActivity, RecurringKindAppointment, RecurringKindTask, RecurringKindAvailability:
	default:
		return invalidRecurring("kind %q is not a recurring kind", v.Kind)
	}
	if strings.TrimSpace(v.Title) == "" || len(v.Title) > RecurringTitleMaxBytes {
		return invalidRecurring("title is required and must be at most %d bytes", RecurringTitleMaxBytes)
	}
	if _, err := LoadRecurringTimeZone(v.TimeZone); err != nil {
		return err
	}
	if _, err := time.Parse(time.DateOnly, v.StartDate); err != nil {
		return invalidRecurring("startDate must be YYYY-MM-DD: %v", err)
	}
	if len(v.Slots) == 0 || len(v.Slots) > RecurringSlotsMax {
		return invalidRecurring("slots must contain 1..%d items", RecurringSlotsMax)
	}
	ids := make(map[string]bool, len(v.Slots))
	for i, slot := range v.Slots {
		id := v.SlotID(i)
		if strings.TrimSpace(id) != id || len(id) > RecurringSlotIDMaxBytes || strings.ContainsAny(id, "/.") {
			return invalidRecurring("slots[%d].id %q is invalid", i, id)
		}
		if ids[id] {
			return invalidRecurring("slots[%d].id %q is duplicated", i, id)
		}
		ids[id] = true
		if len(slot.Weekdays) == 0 {
			return invalidRecurring("slots[%d].weekdays is required", i)
		}
		for j, weekday := range slot.Weekdays {
			if _, ok := weekday.GoWeekday(); !ok {
				return invalidRecurring("slots[%d].weekdays[%d] %q is unknown", i, j, weekday)
			}
			if slices.Contains(slot.Weekdays[:j], weekday) {
				return invalidRecurring("slots[%d].weekdays[%d] %q is duplicated", i, j, weekday)
			}
		}
		if _, err := time.Parse("15:04", slot.Start); err != nil || len(slot.Start) != 5 {
			return invalidRecurring("slots[%d].start must be HH:MM", i)
		}
		if slot.DurationMinutes <= 0 || slot.DurationMinutes > RecurringDurationMaxMinutes {
			return invalidRecurring("slots[%d].durationMinutes must be 1..%d", i, RecurringDurationMaxMinutes)
		}
	}
	if err := ValidateRecurringParticipants(v.Participants); err != nil {
		return err
	}
	for _, extensionID := range slices.Sorted(maps.Keys(v.Extensions)) {
		if strings.TrimSpace(extensionID) == "" {
			return invalidRecurring("extensions has an empty extension ID")
		}
		if err := ValidateRecurringExtensionData(v.Extensions[extensionID]); err != nil {
			return invalidRecurring("extensions[%s]: %v", extensionID, err)
		}
	}
	return nil
}

// ValidateRecurringExtensionData validates an extension's data: a JSON
// object (not an array, string, number, boolean or null). Its numbers are
// read back as IEEE-754 doubles (see RecurringHappeningsFacade
// .SetExtensionData).
func ValidateRecurringExtensionData(data json.RawMessage) error {
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil || object == nil {
		return invalidRecurring("extension data must be a JSON object")
	}
	return nil
}

// Fingerprint is a stable hash of the full payload, used to tell an identical
// replay from a RequestID conflict. Call it on a validated request.
func (v CreateRecurringHappeningRequest) Fingerprint() string {
	canonical := v
	canonical.Extensions = nil
	// Normalise defaulted slot IDs so "" and its explicit default are equal.
	canonical.Slots = make([]RecurringWeeklySlot, len(v.Slots))
	for i, slot := range v.Slots {
		slot.ID = v.SlotID(i)
		canonical.Slots[i] = slot
	}
	extensions := make(map[string]any, len(v.Extensions))
	for id, data := range v.Extensions {
		var decoded any
		_ = json.Unmarshal(data, &decoded)
		extensions[id] = decoded
	}
	encoded, _ := json.Marshal(struct {
		Request    CreateRecurringHappeningRequest
		Extensions map[string]any
	}{canonical, extensions})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// ValidateRecurringRequestID validates an idempotency key: 1..
// RecurringRequestIDMaxBytes of valid UTF-8 without control characters or
// surrounding whitespace.
func ValidateRecurringRequestID(requestID string) error {
	if strings.TrimSpace(requestID) == "" || len(requestID) > RecurringRequestIDMaxBytes {
		return invalidRecurring("requestID is required and must be at most %d bytes", RecurringRequestIDMaxBytes)
	}
	if !isCleanText(requestID) {
		return invalidRecurring("requestID must be valid UTF-8 without control characters or surrounding whitespace, got %q", requestID)
	}
	return nil
}

// ValidateRecurringSpaceID validates a space ID argument the way Space keys
// need it (coretypes.ValidateSpaceID), wrapping ErrInvalidRecurringRequest.
func ValidateRecurringSpaceID(spaceID string) error {
	if err := coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)); err != nil {
		return invalidRecurring("%v", err)
	}
	return nil
}

// ValidateRecurringHappeningID validates a happening ID argument as a
// storable document ID: 1..RecurringHappeningIDMaxBytes of valid UTF-8
// without control characters, surrounding spaces or "/", and none of the IDs
// Firestore reserves ("." and ".." and IDs matching __.*__).
func ValidateRecurringHappeningID(happeningID string) error {
	if happeningID == "" || len(happeningID) > RecurringHappeningIDMaxBytes || strings.Contains(happeningID, "/") || !isCleanText(happeningID) {
		return invalidRecurring("happeningID is required, at most %d bytes of valid UTF-8 without control characters, surrounding spaces or %q, got %q",
			RecurringHappeningIDMaxBytes, "/", happeningID)
	}
	if happeningID == "." || happeningID == ".." || len(happeningID) >= 4 && strings.HasPrefix(happeningID, "__") && strings.HasSuffix(happeningID, "__") {
		return invalidRecurring("happeningID %q is reserved", happeningID)
	}
	return nil
}

// RecurringHappeningIDMaxBytes bounds a happening ID (Firestore's document
// ID limit).
const RecurringHappeningIDMaxBytes = 1500

// isCleanText reports whether s is valid UTF-8 without control characters
// or surrounding whitespace.
func isCleanText(s string) bool {
	if !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	return strings.IndexFunc(s, unicode.IsControl) < 0
}

// ValidateRecurringParticipants validates a participant ID list (may be empty):
// at most RecurringParticipantsMax distinct, non-blank IDs of at most
// RecurringParticipantIDMaxBytes each. Event Happening requests follow the
// same rules, reported as ErrInvalidEventHappening by their facade.
func ValidateRecurringParticipants(participants []string) error {
	if err := validateParticipantIDs(participants); err != nil {
		return invalidRecurring("%v", err)
	}
	return nil
}

// validateParticipantIDs is the one rule set for the participant IDs stored on
// a Happening, whichever facade writes them.
func validateParticipantIDs(participants []string) error {
	if len(participants) > RecurringParticipantsMax {
		return fmt.Errorf("participants must contain at most %d items", RecurringParticipantsMax)
	}
	for i, id := range participants {
		if strings.TrimSpace(id) == "" || len(id) > RecurringParticipantIDMaxBytes {
			return fmt.Errorf("participants[%d] is empty or too long", i)
		}
		if slices.Contains(participants[:i], id) {
			return fmt.Errorf("participants[%d] %q is duplicated", i, id)
		}
	}
	return nil
}

// RecurringMutationOptions are the optional conditions of a recurring
// mutation. The zero value sets none.
type RecurringMutationOptions struct {
	// ExpectedVersion, when not nil, is the RecurringHappening.Version the
	// mutation is based on; another stored Version refuses it. 0 is a real
	// expectation (a Happening no occurrence mutation has touched yet), not
	// "unset".
	ExpectedVersion *int64
}

// Validate checks the options in isolation. Errors wrap
// ErrInvalidRecurringRequest.
func (v RecurringMutationOptions) Validate() error {
	if v.ExpectedVersion != nil && (*v.ExpectedVersion < 0 || *v.ExpectedVersion > EventHappeningMaxSafeInteger) {
		return invalidRecurring("expectedVersion must be between 0 and %d", EventHappeningMaxSafeInteger)
	}
	return nil
}

// LoadRecurringTimeZone loads an explicit IANA zone. Empty, "Local" and unknown
// names are rejected (never silently treated as UTC).
func LoadRecurringTimeZone(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, invalidRecurring("timeZone must be an explicit IANA TZDB name")
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, invalidRecurring("timeZone %q is not an IANA TZDB name: %v", name, err)
	}
	return location, nil
}

// ResolveLocalTime returns the instant of a local wall-clock time in loc with
// the documented DST policy: a time inside a DST gap moves forward by the
// size of the gap (02:30 on a spring-forward night becomes 03:30), and an
// ambiguous time during a fall-back fold takes the earlier instant.
func ResolveLocalTime(year int, month time.Month, day, hour, minute int, loc *time.Location) time.Time {
	naive := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	probe := time.Date(year, month, day, 12, 0, 0, 0, loc)
	_, offsetBefore := probe.Add(-36 * time.Hour).Zone()
	_, offsetAfter := probe.Add(36 * time.Hour).Zone()
	// At a fall-back fold the pre-transition offset is the larger one, so its
	// candidate is the earlier instant: the first match wins.
	for _, offset := range []int{offsetBefore, offsetAfter} {
		candidate := naive.Add(-time.Duration(offset) * time.Second).In(loc)
		if sameWallClock(candidate, year, month, day, hour, minute) {
			return candidate
		}
	}
	// DST gap: interpret with the pre-transition offset, which moves forward.
	return naive.Add(-time.Duration(offsetBefore) * time.Second).In(loc)
}

func sameWallClock(t time.Time, year int, month time.Month, day, hour, minute int) bool {
	y, m, d := t.Date()
	return y == year && m == month && d == day && t.Hour() == hour && t.Minute() == minute
}

// ValidateOccurrenceStart checks that start is a nonzero, whole local
// wall-clock minute in loc, with a year in 0001..9999. The later instant of
// a fall-back fold fails because it does not round-trip through ResolveLocalTime.
func ValidateOccurrenceStart(start time.Time, loc *time.Location) error {
	if start.IsZero() {
		return invalidRecurring("start is required")
	}
	local := start.In(loc)
	if err := validateOccurrenceLocalMinute(local, "start"); err != nil {
		return err
	}
	if resolved := ResolveLocalTime(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), loc); !resolved.Equal(start) {
		return invalidRecurring("start %s is the later instant of an ambiguous local time in %s; it cannot be stored", start.UTC().Format(time.RFC3339), loc)
	}
	return nil
}

// ValidateOccurrenceEnd checks that the elapsed end is storable as a local
// wall-clock minute in loc, with a year in 0001..9999. Either instant of an
// ambiguous end is valid because the start and elapsed duration resolve it.
func ValidateOccurrenceEnd(end time.Time, loc *time.Location) error {
	return validateOccurrenceLocalMinute(end.In(loc), "end")
}

func validateOccurrenceLocalMinute(local time.Time, field string) error {
	if local.Second() != 0 || local.Nanosecond() != 0 {
		return invalidRecurring("%s must be a whole local minute", field)
	}
	if local.Year() < 1 || local.Year() > 9999 {
		return invalidRecurring("local %s year must be in 0001..9999, got %d", field, local.Year())
	}
	return nil
}

// AppendRequestID records an applied request ID, keeping at most
// RecurringRequestIDHistoryMin most recent entries.
func AppendRequestID(history []string, requestID string) []string {
	history = append(history, requestID)
	if extra := len(history) - RecurringRequestIDHistoryMin; extra > 0 {
		history = append([]string(nil), history[extra:]...)
	}
	return history
}

// RecurringHappeningDisposition reports whether a create made a new Happening.
type RecurringHappeningDisposition string

const (
	RecurringHappeningCreated RecurringHappeningDisposition = "created"
	RecurringHappeningReused  RecurringHappeningDisposition = "reused"
)

// RecurringHappeningMutation is the result of CreateRecurringHappening.
type RecurringHappeningMutation struct {
	HappeningID string
	// SlotIDs are the effective slot IDs in request order.
	SlotIDs     []string
	Disposition RecurringHappeningDisposition
}
