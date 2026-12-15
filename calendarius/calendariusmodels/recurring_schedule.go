package calendariusmodels

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	RecurringRequestIDMaxBytes = 200
	// RecurringRequestIDReservedPrefix starts the entries a provider records
	// next to applied request IDs (e.g. released reservations); request IDs
	// may not start with it, so the two never collide.
	RecurringRequestIDReservedPrefix = "~"
	RecurringTitleMaxBytes           = 100
	RecurringReasonMaxBytes          = 10000
	RecurringSlotsMax                = 50
	RecurringParticipantsMax         = 100
	RecurringParticipantIDMaxBytes   = 200
	RecurringSlotIDMaxBytes          = 50
	// RecurringDurationMaxMinutes bounds one occurrence (or availability
	// window) to a single day.
	RecurringDurationMaxMinutes = 24 * 60
	// OccurrenceRescheduleMaxShift bounds how far a rescheduled occurrence may
	// move from its original start. Providers rely on it to find moved
	// occurrences when expanding a window.
	OccurrenceRescheduleMaxShift = 31 * 24 * time.Hour
	// RecurringRequestIDHistoryMin is how many applied request IDs a provider
	// keeps per occurrence (and per Happening for SetParticipants), at least.
	// Provider records (RecurringRequestIDReservedPrefix) are kept apart: they
	// have their own allowance of the same size and never evict a request ID.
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
	for extensionID, data := range v.Extensions {
		if strings.TrimSpace(extensionID) == "" {
			return invalidRecurring("extensions has an empty extension ID")
		}
		if err := ValidateRecurringExtensionData(data); err != nil {
			return invalidRecurring("extensions[%s]: %v", extensionID, err)
		}
	}
	return nil
}

// ValidateRecurringExtensionData validates an extension's data: a JSON
// object (not an array, string, number, boolean or null), so it reads back
// exactly as written.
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
// surrounding whitespace, not starting with RecurringRequestIDReservedPrefix.
func ValidateRecurringRequestID(requestID string) error {
	if strings.TrimSpace(requestID) == "" || len(requestID) > RecurringRequestIDMaxBytes {
		return invalidRecurring("requestID is required and must be at most %d bytes", RecurringRequestIDMaxBytes)
	}
	if !isCleanText(requestID) {
		return invalidRecurring("requestID must be valid UTF-8 without control characters or surrounding whitespace, got %q", requestID)
	}
	if strings.HasPrefix(requestID, RecurringRequestIDReservedPrefix) {
		return invalidRecurring("requestID must not start with %q: that prefix is reserved for provider bookkeeping", RecurringRequestIDReservedPrefix)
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

// ValidateRecurringParticipants validates a participant ID list (may be empty).
func ValidateRecurringParticipants(participants []string) error {
	if len(participants) > RecurringParticipantsMax {
		return invalidRecurring("participants must contain at most %d items", RecurringParticipantsMax)
	}
	for i, id := range participants {
		if strings.TrimSpace(id) == "" || len(id) > RecurringParticipantIDMaxBytes {
			return invalidRecurring("participants[%d] is empty or too long", i)
		}
		if slices.Contains(participants[:i], id) {
			return invalidRecurring("participants[%d] %q is duplicated", i, id)
		}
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

// ValidateOccurrenceStart checks that start is storable as a local wall-clock
// minute in loc: providers keep occurrence starts with minute precision as
// local time, so an instant with seconds, or one that does not round-trip
// through ResolveLocalTime (the second, later pass through a fall-back fold),
// is rejected rather than silently moved.
func ValidateOccurrenceStart(start time.Time, loc *time.Location) error {
	if start.IsZero() || start.Second() != 0 || start.Nanosecond() != 0 {
		return invalidRecurring("start must be a whole minute")
	}
	local := start.In(loc)
	if resolved := ResolveLocalTime(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), loc); !resolved.Equal(start) {
		return invalidRecurring("start %s is the later instant of an ambiguous local time in %s; it cannot be stored", start.UTC().Format(time.RFC3339), loc)
	}
	return nil
}

// AppendRequestID records an applied request ID, or a provider record
// (starting with RecurringRequestIDReservedPrefix), in history. It keeps the
// RecurringRequestIDHistoryMin most recent entries of each kind, in order, so
// provider records never evict request IDs and the other way round.
func AppendRequestID(history []string, requestID string) []string {
	reserved := strings.HasPrefix(requestID, RecurringRequestIDReservedPrefix)
	history = append(history, requestID)
	extra := -RecurringRequestIDHistoryMin
	for _, id := range history {
		if strings.HasPrefix(id, RecurringRequestIDReservedPrefix) == reserved {
			extra++
		}
	}
	if extra <= 0 {
		return history
	}
	kept := make([]string, 0, len(history)-extra)
	for _, id := range history {
		if extra > 0 && strings.HasPrefix(id, RecurringRequestIDReservedPrefix) == reserved {
			extra-- // the oldest of this kind
			continue
		}
		kept = append(kept, id)
	}
	return kept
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
