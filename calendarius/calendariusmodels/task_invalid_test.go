package calendariusmodels

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func validResponsibilityRequest() CreateScheduledResponsibilityRequest {
	return CreateScheduledResponsibilityRequest{
		RequestID: "request1",
		Spec: ScheduledResponsibilitySpec{
			Title: "Bins", TimeZone: "Europe/Dublin", FirstDate: "2026-09-07", Weekday: "mo", StartTime: "19:00",
			Assignment: ResponsibilityAssignmentPolicy{Mode: ResponsibilityAssignmentRotating, RosterContactIDs: []string{"alice", "bob"}},
		},
		HappeningFields: &ResponsibilityHappeningFields{Related: json.RawMessage(`{}`)},
	}
}

func TestCreateScheduledResponsibilityRequestInvalidCases(t *testing.T) {
	type request = CreateScheduledResponsibilityRequest
	runInvalidCases(t, validResponsibilityRequest, request.Validate, map[string]invalidCase[request]{
		"request ID":       {"requestID is required", func(r *request) { r.RequestID = " request1" }},
		"title":            {"title is required", func(r *request) { r.Spec.Title = " " }},
		"description":      {"description exceeds 5000 bytes", func(r *request) { r.Spec.Description = strings.Repeat("a", 5001) }},
		"Local zone":       {"timeZone must be an IANA timezone", func(r *request) { r.Spec.TimeZone = "Local" }},
		"unknown zone":     {"timeZone must be an IANA timezone", func(r *request) { r.Spec.TimeZone = "Mars/Olympus" }},
		"first date":       {"firstDate must be YYYY-MM-DD", func(r *request) { r.Spec.FirstDate = "monday" }},
		"unknown weekday":  {"weekday must match firstDate", func(r *request) { r.Spec.Weekday = "monday" }},
		"other weekday":    {"weekday must match firstDate", func(r *request) { r.Spec.Weekday = "tu" }},
		"start":            {"startTime must be HH:MM", func(r *request) { r.Spec.StartTime = "evening" }},
		"duration":         {"durationMinutes is outside", func(r *request) { r.Spec.DurationMinutes = -1 }},
		"mode":             {"assignment.mode must be", func(r *request) { r.Spec.Assignment.Mode = "" }},
		"empty roster":     {"must contain 1..50 contacts", func(r *request) { r.Spec.Assignment.RosterContactIDs = nil }},
		"fixed pair":       {"fixed assignment requires exactly one", func(r *request) { r.Spec.Assignment.Mode = ResponsibilityAssignmentFixed }},
		"foreign contact":  {"rosterContactIDs[1] is not a valid same-Space contact ID", func(r *request) { r.Spec.Assignment.RosterContactIDs[1] = "bob@other" }},
		"repeated contact": {"rosterContactIDs[1] is duplicated", func(r *request) { r.Spec.Assignment.RosterContactIDs[1] = "alice" }},
		"related":          {"happeningFields.related must be a JSON object", func(r *request) { r.HappeningFields.Related = json.RawMessage(`[]`) }},
		"extension": {"happeningFields.ext contains an invalid extension payload", func(r *request) {
			r.HappeningFields.Ext = map[string]json.RawMessage{"listus": json.RawMessage(`[]`)}
		}},
	})
	withoutFields := validResponsibilityRequest()
	withoutFields.HappeningFields = nil
	if err := withoutFields.Validate(); err != nil {
		t.Fatalf("optional happening fields: %v", err)
	}
}

func TestCompleteResponsibilityOccurrenceRequestInvalidCases(t *testing.T) {
	type request = CompleteResponsibilityOccurrenceRequest
	start := time.Date(2026, 9, 7, 18, 0, 0, 0, time.UTC)
	runInvalidCases(t, func() request {
		return request{RequestID: "request1", Ref: ResponsibilityOccurrenceRef{HappeningID: "h1", SlotID: "0", Date: "2026-09-07", Start: start, End: start.Add(time.Hour)}}
	}, request.Validate, map[string]invalidCase[request]{
		"request ID": {"requestID is required", func(r *request) { r.RequestID = "" }},
		"slot":       {"happeningID and slotID are required", func(r *request) { r.Ref.SlotID = "" }},
		"date":       {"occurrence date must be YYYY-MM-DD", func(r *request) { r.Ref.Date = "" }},
		"end":        {"must be ordered", func(r *request) { r.Ref.End = r.Ref.Start }},
	})
}

func TestMutateSourceLinkedDateTaskRequestInvalidCases(t *testing.T) {
	type request = MutateSourceLinkedDateTaskRequest
	runInvalidCases(t, validLinkedTaskRequest, request.Validate, map[string]invalidCase[request]{
		"operation":            {"operationID is required", func(r *request) { r.OperationID = "" }},
		"revision":             {"expectedRevision must not be negative", func(r *request) { r.ExpectedRevision = -1 }},
		"owner":                {"ownerSpaceID:", func(r *request) { r.Source.OwnerSpaceID = "" }},
		"namespace":            {"namespace must be a trimmed non-empty identifier", func(r *request) { r.Source.Namespace = "" }},
		"record":               {"recordID must be a trimmed non-empty identifier", func(r *request) { r.Source.RecordID = " debt1" }},
		"unsafe record":        {"recordID: must not contain whitespace", func(r *request) { r.Source.RecordID = "debt 1" }},
		"line":                 {"lineID must be a trimmed non-empty identifier", func(r *request) { r.Source.LineID = "" }},
		"control line":         {"lineID must not contain control characters", func(r *request) { r.Source.LineID = "a\nb" }},
		"title":                {"title must be trimmed", func(r *request) { r.Title = "" }},
		"due date":             {"invalid dueDate: parsing time", func(r *request) { r.DueDate = "2026-02-30" }},
		"state":                {`unsupported state "paused"`, func(r *request) { r.State = "paused" }},
		"active undated":       {"active task requires dueDate", func(r *request) { r.DueDate = "" }},
		"action alone":         {"actionID requires actionDisposition", func(r *request) { r.ActionDisposition = "" }},
		"disposition alone":    {"actionDisposition requires actionID", func(r *request) { r.ActionID = "" }},
		"action":               {"actionID must be trimmed", func(r *request) { r.ActionID = " open" }},
		"disposition":          {`unsupported actionDisposition "execute"`, func(r *request) { r.ActionDisposition = "execute" }},
		"nil related":          {"related must be an array", func(r *request) { r.Related = nil }},
		"no related":           {"related must have 1 to 4 items", func(r *request) { r.Related = r.Related[:0] }},
		"related ref":          {"related[0]: itemRef:", func(r *request) { r.Related[0].ItemRef.ItemID = "" }},
		"related role":         {"related[0]: related role must be a trimmed non-empty", func(r *request) { r.Related[0].Role = "" }},
		"repeated related ref": {"related[1] duplicates an earlier reference", func(r *request) { r.Related = append(r.Related, r.Related[0]) }},
	})
}

func TestSourceLinkedDateTaskWithoutAction(t *testing.T) {
	request := validLinkedTaskRequest()
	task := SourceLinkedDateTask{HappeningID: "h1", Revision: 1, Source: request.Source, Title: request.Title, State: SourceLinkedDateTaskCompleted}
	if err := task.Validate(); err != nil {
		t.Fatalf("completed task without an action or due date: %v", err)
	}
	task.Revision = 0
	assertRejected(t, task.Validate(), "happeningID and positive revision are required")
}
