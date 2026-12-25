package contract4debtus

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

// invalidCase mutates one field of an otherwise valid value and names the
// error text that identifies the rule expected to reject it.
type invalidCase[T any] struct {
	want   string
	mutate func(*T)
}

func assertRejected(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("error = %v, want ErrInvalidRequest", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want it to mention %q", err, want)
	}
}

func runInvalidCases[T any](t *testing.T, valid func() T, validate func(T) error, cases map[string]invalidCase[T]) {
	t.Helper()
	if err := validate(valid()); err != nil {
		t.Fatalf("fixture is invalid: %v", err)
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			value := valid()
			c.mutate(&value)
			assertRejected(t, validate(value), c.want)
		})
	}
}

func TestFormatSourceRepaymentBrowserTimeRejectsImpreciseInstants(t *testing.T) {
	for name, c := range map[string]struct {
		value time.Time
		want  string
	}{
		"zero":            {want: "is required"},
		"non-UTC":         {value: time.Date(2026, 9, 6, 8, 0, 0, 0, time.FixedZone("plus-one", 3600)), want: "must be UTC"},
		"sub-millisecond": {value: time.Date(2026, 9, 6, 8, 0, 0, 1, time.UTC), want: "millisecond precision"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := FormatSourceRepaymentBrowserTime(c.value)
			assertRejected(t, err, c.want)
			if got != "" {
				t.Fatalf("formatted %q alongside an error", got)
			}
		})
	}
}

func TestExactMinorAmountString(t *testing.T) {
	for value, want := range map[ExactMinorAmountString]string{
		"":                     "canonical",
		"01":                   "canonical",
		"-1":                   "canonical",
		"1.0":                  "canonical",
		"99999999999999999999": "canonical",
		"9223372036854775808":  "exceeds signed 64-bit",
	} {
		_, err := value.MinorUnits()
		assertRejected(t, err, want)
	}
	if got, err := ExactMinorAmountString("9223372036854775807").MinorUnits(); err != nil || got != math.MaxInt64 {
		t.Fatalf("MinorUnits(max) = %d, %v", got, err)
	}

	amount := ExactMinorAmountString("7")
	assertRejected(t, json.Unmarshal([]byte(`"x"`), &amount), "canonical")
	if amount != "7" {
		t.Fatalf("failed decode overwrote the amount with %q", amount)
	}
}

func TestReconcileRequestInvalidCases(t *testing.T) {
	type request = ReconcileSourceObligationsRequest
	runInvalidCases(t, func() request { return validRequest(t) }, request.Validate, map[string]invalidCase[request]{
		"source space":    {"source spaceID", func(r *request) { r.Source.SpaceID = "" }},
		"source record":   {"source recordID", func(r *request) { r.Source.RecordID = "" }},
		"first revision":  {"new revision", func(r *request) { r.NewRevision = 0 }},
		"last revision":   {"new revision", func(r *request) { r.ExpectedPreviousRevision = math.MaxUint64 }},
		"line ID":         {"lineID", func(r *request) { r.DesiredLines[0].LineID = "" }},
		"debtor contact":  {"debtor contactID", func(r *request) { r.DesiredLines[0].Debtor.ContactID = "" }},
		"currency length": {"currency", func(r *request) { r.DesiredLines[0].Currency = "EURO" }},
		"namespace empty": {"source namespace", func(r *request) { r.Source.Namespace = "" }},
	})
}

func TestReconcileResultInvalidCases(t *testing.T) {
	receipt := &SourceObligationsReceipt{ReceiptID: "receipt-1"}
	for name, c := range map[string]struct {
		result ReconcileSourceObligationsResult
		want   string
	}{
		"pending with reason":    {ReconcileSourceObligationsResult{PostingStatus: PostingStatusPending, AttentionReason: "x"}, "pending result cannot contain an attention reason"},
		"applied with reason":    {ReconcileSourceObligationsResult{PostingStatus: PostingStatusApplied, AppliedReceipt: receipt, AttentionReason: "x"}, "applied result cannot contain an attention reason"},
		"attention with receipt": {ReconcileSourceObligationsResult{PostingStatus: PostingStatusAttention, AppliedReceipt: receipt, AttentionReason: "x"}, "attention result cannot contain an applied receipt"},
		"unknown status":         {ReconcileSourceObligationsResult{PostingStatus: "done"}, `unknown posting status "done"`},
	} {
		t.Run(name, func(t *testing.T) { assertRejected(t, c.result.Validate(), c.want) })
	}
}

func validDueDateResult() SourceObligationDueDateResult {
	return SourceObligationDueDateResult{
		ContractVersion: SourceDueDateContractVersion,
		Source:          SourceRef{Namespace: "splitus", SpaceID: "family1", RecordID: "bill1"},
		LineID:          "bea-to-alex", Revision: 1, DueDate: "2026-09-30", HappeningID: "task1",
		State:     SourceObligationDueDateActive,
		UpdatedAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), UpdatedBy: "owner",
	}
}

func TestSourceObligationStatusInvalidCases(t *testing.T) {
	type status = SourceObligationStatus
	valid := func() status {
		s := validSourceRepaymentResult(validSourceRepaymentRequest()).Obligation
		dueDate := validDueDateResult()
		s.DueDate = &dueDate
		return s
	}
	runInvalidCases(t, valid, status.Validate, map[string]invalidCase[status]{
		"line ID":                 {"lineID", func(s *status) { s.LineID = "" }},
		"no obligations":          {"1 to 256 obligation IDs", func(s *status) { s.ObligationIDs = nil }},
		"too many obligations":    {"1 to 256 obligation IDs", func(s *status) { s.ObligationIDs = make([]string, MaxSourceObligationIDs+1) }},
		"empty obligation":        {"obligation ID", func(s *status) { s.ObligationIDs = []string{""} }},
		"duplicate obligation":    {`duplicate obligation ID "o1"`, func(s *status) { s.ObligationIDs = []string{"o1", "o1"} }},
		"settlement status":       {"unknown settlement status", func(s *status) { s.Status = "paid" }},
		"repayment capability":    {"disabled repayment capability", func(s *status) { s.RepaymentCapability = &SourceObligationRepaymentCapability{} }},
		"invalid due-date task":   {"happeningID", func(s *status) { s.DueDate.HappeningID = "" }},
		"due-date task elsewhere": {"due-date task lineID differs", func(s *status) { s.DueDate.LineID = "other" }},
	})
}

func TestSourceObligationActivityInvalidCases(t *testing.T) {
	type activity = SourceObligationActivity
	valid := func() activity { return validSourceRepaymentResult(validSourceRepaymentRequest()).Repayment }
	runInvalidCases(t, valid, activity.Validate, map[string]invalidCase[activity]{
		"activity ID":    {"activityID", func(a *activity) { a.ActivityID = "" }},
		"empty line":     {"activity lineID", func(a *activity) { a.LineIDs = []string{""} }},
		"duplicate line": {`duplicate activity lineID "l1"`, func(a *activity) { a.LineIDs = []string{"l1", "l1"} }},
		"from space":     {"from spaceID", func(a *activity) { a.From.SpaceID = "" }},
		"to contact":     {"to contactID", func(a *activity) { a.To.ContactID = "" }},
		"cross space":    {"same source Space", func(a *activity) { a.To.SpaceID = "foreign" }},
		"same party":     {"contacts must differ", func(a *activity) { a.To = a.From }},
		"kind":           {"unknown source activity kind", func(a *activity) { a.Kind = "gift" }},
		"currency":       {"currency", func(a *activity) { a.Currency = "eur" }},
		"amount":         {"must be positive", func(a *activity) { a.AmountMinor = 0 }},
		"occurred at":    {"occurredAt is required", func(a *activity) { a.OccurredAt = time.Time{} }},
	})
}

func TestListActivitiesRequestInvalidCases(t *testing.T) {
	type request = ListSourceObligationActivitiesRequest
	valid := func() request {
		return request{Source: SourceRef{Namespace: "splitus", SpaceID: "s1", RecordID: "r1"}, ActorUserID: "u1", PageSize: 1, Cursor: strings.Repeat("c", 4096)}
	}
	runInvalidCases(t, valid, request.Validate, map[string]invalidCase[request]{
		"source": {"source namespace", func(r *request) { r.Source.Namespace = "Splitus" }},
		"actor":  {"actor userID", func(r *request) { r.ActorUserID = "" }},
		"cursor": {"longer than 4096", func(r *request) { r.Cursor += "c" }},
	})
}

func TestDecodeRepaymentRequestReportsWhichStageFailed(t *testing.T) {
	const valid = `{"contractVersion":1,"source":{"namespace":"splitus","spaceID":"s1","recordID":"r1"},"lineID":"l1","obligationID":"o1","currency":"EUR","amountMinor":"1","repaidAt":"2026-09-06T08:30:00Z","operationKey":"k1"}`
	for name, c := range map[string]struct{ payload, want string }{
		"syntax":          {"{", "decode:"},
		"second value":    {valid + "{}", "multiple JSON values"},
		"trailing syntax": {valid + "}", "trailing JSON:"},
		"validation":      {strings.Replace(valid, `"EUR"`, `"eur"`, 1), "currency"},
	} {
		t.Run(name, func(t *testing.T) {
			request, err := DecodeRecordSourceObligationRepaymentRequest(strings.NewReader(c.payload), "u1")
			assertRejected(t, err, c.want)
			if request != (RecordSourceObligationRepaymentRequest{}) {
				t.Fatalf("returned a partial request with an error: %+v", request)
			}
		})
	}
}

func TestRepaymentResultValidateForInvalidCases(t *testing.T) {
	type result = RecordSourceObligationRepaymentResult
	request := validSourceRepaymentRequest()
	valid := func() result { return validSourceRepaymentResult(request) }
	runInvalidCases(t, valid, func(r result) error { return r.ValidateFor(request) }, map[string]invalidCase[result]{
		"version":    {"result contract version 2", func(r *result) { r.ContractVersion = 2 }},
		"obligation": {"unknown settlement status", func(r *result) { r.Obligation.Status = "" }},
		"repayment":  {"unknown source activity kind", func(r *result) { r.Repayment.Kind = "" }},
	})
	unsupported := request
	unsupported.ContractVersion = 0
	assertRejected(t, valid().ValidateFor(unsupported), "contract version 0")
}

func TestSetSourceObligationDueDateInvalidCases(t *testing.T) {
	type request = SetSourceObligationDueDateRequest
	valid := func() request {
		return request{ContractVersion: 1, Source: SourceRef{Namespace: "splitus", SpaceID: "s1", RecordID: "r1"}, LineID: "l1", Title: "Pay", DueDate: "2028-02-29", TodoListID: "todo", OperationKey: "k1", ActorUserID: "u1"}
	}
	runInvalidCases(t, valid, request.Validate, map[string]invalidCase[request]{
		"version":   {"contract version", func(r *request) { r.ContractVersion = 2 }},
		"source":    {"source spaceID", func(r *request) { r.Source.SpaceID = "" }},
		"line":      {"lineID", func(r *request) { r.LineID = "" }},
		"operation": {"operation key", func(r *request) { r.OperationKey = "" }},
	})
}

func TestSourceObligationDueDateResultInvalidCases(t *testing.T) {
	type result = SourceObligationDueDateResult
	runInvalidCases(t, validDueDateResult, result.Validate, map[string]invalidCase[result]{
		"version":           {"version or revision", func(r *result) { r.ContractVersion = 2 }},
		"source":            {"source recordID", func(r *result) { r.Source.RecordID = "" }},
		"line":              {"lineID", func(r *result) { r.LineID = "" }},
		"happening":         {"happeningID", func(r *result) { r.HappeningID = "" }},
		"updated by":        {"updatedBy", func(r *result) { r.UpdatedBy = "" }},
		"updated at":        {"updatedAt is required", func(r *result) { r.UpdatedAt = time.Time{} }},
		"title":             {"title", func(r *result) { r.Title = " padded" }},
		"due date":          {"YYYY-MM-DD", func(r *result) { r.DueDate = "2026-02-29" }},
		"active without it": {"requires dueDate", func(r *result) { r.DueDate = "" }},
	})
}

func TestValidateDueDateCommandRules(t *testing.T) {
	type command struct {
		title, dueDate, todoListID, actor string
		revision                          uint64
	}
	valid := func() command {
		return command{title: strings.Repeat("x", 100), todoListID: "todo", actor: "u1", revision: maxBrowserSafeInteger}
	}
	validate := func(c command) error {
		return validateDueDateCommand(c.title, c.dueDate, c.todoListID, c.revision, c.actor)
	}
	runInvalidCases(t, valid, validate, map[string]invalidCase[command]{
		"no title":     {"title", func(c *command) { c.title = "" }},
		"padded title": {"title", func(c *command) { c.title = "Pay " }},
		"long title":   {"title", func(c *command) { c.title += "x" }},
		"due date":     {"YYYY-MM-DD", func(c *command) { c.dueDate = "2026-02-30" }},
		"todo list":    {"todoListID", func(c *command) { c.todoListID = " " }},
		"revision":     {"browser safe integer", func(c *command) { c.revision++ }},
		"actor":        {"authenticated actor", func(c *command) { c.actor = "" }},
	})
}

func TestValidateDueDateState(t *testing.T) {
	for _, state := range []SourceObligationDueDateState{SourceObligationDueDateCompleted, SourceObligationDueDateCanceled} {
		if err := validateDueDateState(state, ""); err != nil {
			t.Errorf("%s without a due date: %v", state, err)
		}
	}
	assertRejected(t, validateDueDateState("paused", "2026-09-30"), "unsupported due-date task state")
}

func validTransferDueDateResult() TransferDueDateResult {
	return TransferDueDateResult{
		ContractVersion: 1, SpaceID: "s1", TransferID: "t1", Revision: 1, DueDate: "2026-09-30", HappeningID: "h1",
		State: SourceObligationDueDateActive, UpdatedAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), UpdatedBy: "u1",
		Currency: "EUR", OutstandingMinor: "0",
	}
}

func TestSetTransferDueDateInvalidCases(t *testing.T) {
	type request = SetTransferDueDateRequest
	valid := func() request {
		return request{ContractVersion: 1, SpaceID: "s1", TransferID: "t1", Title: "Pay", OperationKey: "k1", ActorUserID: "u1"}
	}
	runInvalidCases(t, valid, request.Validate, map[string]invalidCase[request]{
		"version":  {"contract version", func(r *request) { r.ContractVersion = 2 }},
		"transfer": {"transferID", func(r *request) { r.TransferID = "" }},
		"actor":    {"authenticated actor", func(r *request) { r.ActorUserID = "" }},
	})
}

func TestTransferDueDateResultInvalidCases(t *testing.T) {
	type result = TransferDueDateResult
	runInvalidCases(t, validTransferDueDateResult, result.Validate, map[string]invalidCase[result]{
		"revision":           {"version or revision", func(r *result) { r.Revision = 0 }},
		"happening":          {"happeningID", func(r *result) { r.HappeningID = "" }},
		"title":              {"title", func(r *result) { r.Title = "padded " }},
		"updated at":         {"updatedAt is required", func(r *result) { r.UpdatedAt = time.Time{} }},
		"lowercase currency": {"currency", func(r *result) { r.Currency = "eur" }},
		// Both were accepted while the check was ToUpper(x) == x on 3 bytes.
		"numeric currency": {"currency", func(r *result) { r.Currency = "123" }},
		"currency symbol":  {"currency", func(r *result) { r.Currency = "€" }},
		"outstanding":      {"outstandingMinor", func(r *result) { r.OutstandingMinor = "-1" }},
		"due date":         {"YYYY-MM-DD", func(r *result) { r.DueDate = "tomorrow" }},
		"state":            {"unsupported due-date task state", func(r *result) { r.State = "" }},
	})
}

func TestGetTransferDueDateInvalidCases(t *testing.T) {
	type request = GetTransferDueDateRequest
	valid := func() request { return request{SpaceID: "s1", TransferID: "t1", ActorUserID: "u1"} }
	runInvalidCases(t, valid, request.Validate, map[string]invalidCase[request]{
		"actor": {"actor", func(r *request) { r.ActorUserID = "" }},
	})
}

func TestRecordTransferRepaymentRequestInvalidCases(t *testing.T) {
	type request = RecordTransferRepaymentRequest
	valid := func() request {
		return request{ContractVersion: 1, SpaceID: "s1", TransferID: "t1", Currency: "EUR", AmountMinor: "1", RepaidAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), OperationKey: "k1", ActorUserID: "u1"}
	}
	runInvalidCases(t, valid, request.Validate, map[string]invalidCase[request]{
		"version":   {"contract version", func(r *request) { r.ContractVersion = 2 }},
		"operation": {"operationKey", func(r *request) { r.OperationKey = "" }},
		"currency":  {"currency", func(r *request) { r.Currency = "123" }},
		"amount":    {"amountMinor must be positive", func(r *request) { r.AmountMinor = "0" }},
		"repaid at": {"UTC with millisecond", func(r *request) { r.RepaidAt = r.RepaidAt.Add(1) }},
	})
}

func TestRecordTransferRepaymentResultInvalidCases(t *testing.T) {
	type result = RecordTransferRepaymentResult
	valid := func() result {
		return result{ContractVersion: 1, SpaceID: "s1", TransferID: "t1", RepaymentID: "p1", OutstandingMinor: "0", FullyRepaid: true, DueDateTask: validTransferDueDateResult()}
	}
	runInvalidCases(t, valid, result.Validate, map[string]invalidCase[result]{
		"version":       {"contract version", func(r *result) { r.ContractVersion = 2 }},
		"repayment ID":  {"repaymentID", func(r *result) { r.RepaymentID = "" }},
		"outstanding":   {"outstandingMinor", func(r *result) { r.OutstandingMinor = "" }},
		"task":          {"happeningID", func(r *result) { r.DueDateTask.HappeningID = "" }},
		"task space":    {"spaceID differs", func(r *result) { r.DueDateTask.SpaceID = "s2" }},
		"task transfer": {"transferID differs", func(r *result) { r.DueDateTask.TransferID = "t2" }},
	})
}
