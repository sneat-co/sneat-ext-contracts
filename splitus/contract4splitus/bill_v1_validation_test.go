package contract4splitus

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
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

func ptr[T any](v T) *T { return &v }

// participants returns n allocations of 0.01 to distinct contacts.
func participants(prefix string, n int) []BillAllocationV1 {
	allocations := make([]BillAllocationV1, n)
	for i := range allocations {
		id := fmt.Sprintf("%s-%d", prefix, i)
		allocations[i] = BillAllocationV1{AllocationID: id, ContactID: id, Amount: "0.01"}
	}
	return allocations
}

func TestExactDecimalStringRejectsNonCanonicalAmounts(t *testing.T) {
	for value, want := range map[ExactDecimalString]string{
		"1.0": "two fraction digits", ".00": "two fraction digits", "-1.00": "two fraction digits",
		"01.00": "not canonical", "1a.00": "non-decimal digit", "1.0x": "non-decimal digit",
	} {
		_, err := value.MinorUnits()
		assertRejected(t, err, want)
	}
	amount := exact("7.00")
	assertRejected(t, json.Unmarshal([]byte(`"7"`), &amount), "two fraction digits")
	if amount != "7.00" {
		t.Fatalf("failed decode overwrote the amount with %q", amount)
	}
}

func TestDecodeCreateBillV1Request(t *testing.T) {
	data, err := json.Marshal(electricityBill())
	if err != nil {
		t.Fatal(err)
	}
	valid := string(data)
	request, err := DecodeCreateBillV1Request(strings.NewReader(valid))
	if err != nil || request.BillID != "electricity-2026-08" || *request.RecurringOccurrence.ExpectedAmount != "80.00" {
		t.Fatalf("Decode() = %+v, %v", request, err)
	}
	for name, c := range map[string]struct{ payload, want string }{
		"second value":    {valid + "{}", "multiple JSON values"},
		"trailing syntax": {valid + "}", "trailing JSON:"},
		"validation":      {strings.Replace(valid, `"EUR"`, `"XXX"`, 1), "unsupported Splitus currency"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeCreateBillV1Request(strings.NewReader(c.payload))
			assertRejected(t, err, c.want)
			if got.BillID != "" {
				t.Fatalf("returned a partial request with an error: %+v", got)
			}
		})
	}
}

func TestValidateAuthenticatedRecorderRejectsUnsafeIdentity(t *testing.T) {
	assertRejected(t, electricityBill().ValidateAuthenticatedRecorder(""), "authenticatedUserID")
}

func TestCreateBillV1RequestInvalidCases(t *testing.T) {
	type request = CreateBillV1Request
	runInvalidCases(t, electricityBill, request.Validate, map[string]invalidCase[request]{
		"version":         {"contract version", func(r *request) { r.ContractVersion = 2 }},
		"title":           {"title is empty", func(r *request) { r.Title = ptr("") }},
		"title control":   {"title contains a control", func(r *request) { r.Title = ptr("a\tb") }},
		"kind":            {"unsupported billKind", func(r *request) { r.BillKind = "rent" }},
		"zero amount":     {"actualAmount must be positive", func(r *request) { r.ActualAmount = "0.00" }},
		"utility missing": {"only for utility bills", func(r *request) { r.Utility = nil }},
		"utility kind":    {"unsupported utilityKind", func(r *request) { r.Utility.UtilityKind = "coal" }},
		"provider name":   {"providerName", func(r *request) { r.Utility.ProviderName = ptr(" x") }},
		"period start":    {"startDate", func(r *request) { r.Utility.Period.StartDate = "2026-02-30" }},
		"period end":      {"endDate must be a real", func(r *request) { r.Utility.Period.EndDate = "2026-9-1" }},
		"period order":    {"must not precede", func(r *request) { r.Utility.Period.EndDate = "2026-07-31" }},

		"happening":            {"happeningID", func(r *request) { r.RecurringOccurrence.HappeningID = "" }},
		"occurrence":           {"occurrenceID", func(r *request) { r.RecurringOccurrence.OccurrenceID = "" }},
		"charge":               {"chargeID", func(r *request) { r.RecurringOccurrence.ChargeID = "a/b" }},
		"comparison alone":     {"when expectedAmount is absent", func(r *request) { r.RecurringOccurrence.ExpectedAmount = nil }},
		"zero expected":        {"expectedAmount must be positive", func(r *request) { r.RecurringOccurrence.ExpectedAmount = ptr(exact("0.00")) }},
		"wrong decrease":       {"comparison does not match", func(r *request) { r.RecurringOccurrence.ExpectedAmount = ptr(exact("90.01")) }},
		"zero standing":        {"standingChargeAmount must be positive", func(r *request) { r.RecurringOccurrence.StandingChargeAmount = ptr(exact("0.00")) }},
		"standing over actual": {"standing charge cannot exceed", func(r *request) { r.RecurringOccurrence.StandingChargeAmount = ptr(exact("90.01")) }},
		"previous ID":          {"previousComparable.billID", func(r *request) { r.RecurringOccurrence.PreviousComparable.BillID = "" }},
		"previous is itself":   {"different billID", func(r *request) { r.RecurringOccurrence.PreviousComparable.BillID = r.BillID }},
		"previous amount":      {"two fraction digits", func(r *request) { r.RecurringOccurrence.PreviousComparable.ActualAmount = "85" }},

		"no payers":            {"paidAllocations must contain", func(r *request) { r.PaidAllocations = nil }},
		"no debtors":           {"owedAllocations must contain", func(r *request) { r.OwedAllocations = nil }},
		"allocation ID":        {"paidAllocations[0].allocationID", func(r *request) { r.PaidAllocations[0].AllocationID = "" }},
		"allocation contact":   {"paidAllocations[0].contactID", func(r *request) { r.PaidAllocations[0].ContactID = "" }},
		"allocation amount":    {"paidAllocations must be positive", func(r *request) { r.PaidAllocations[0].Amount = "0.00" }},
		"duplicate allocation": {"duplicate allocation", func(r *request) { r.OwedAllocations[1].AllocationID = "owed-alex" }},
		"duplicate contact":    {"duplicate contact", func(r *request) { r.OwedAllocations[1].ContactID = "alex-contact" }},
		"one participant":      {"2 to 256 participants", func(r *request) { r.OwedAllocations = r.PaidAllocations }},
		"too many participants": {"2 to 256 participants", func(r *request) {
			r.PaidAllocations, r.OwedAllocations = participants("p", 200), participants("o", 200)
		}},
		"paid mismatch": {"paid allocations must reconcile", func(r *request) { r.PaidAllocations[0].Amount = "89.99" }},
	})
}

func validSourceEffect() ResolvedSourceEffectV1 {
	return ResolvedSourceEffectV1{
		PriceID: "month1", PriceRevision: 2, ExpectedAmount: "120.00", SourceAttributionCaptured: true,
		AssetIDs: []string{"home1"}, ContactLinks: []SourceContactLinkV1{{ContactID: "child1", Roles: []string{"participant"}}},
		OwnerSpaceID: "family1", AgreementID: "agreement1", EnrollmentID: "enrollment1", ChargeID: "charge1", OccurrenceID: "month:2026-09",
		Direction: "expense", TemporalBasis: "contract_period_cost",
		EconomicPeriod:      &BillingPeriodV1{StartDate: "2026-09-01", EndDate: "2026-09-30"},
		ContactAttributions: []SourceAttributionV1{{ID: "child1", Amount: "70.00"}, {ID: "child2", Amount: "50.00"}},
	}
}

func TestResolvedSourceEffectV1InvalidCases(t *testing.T) {
	type effect = ResolvedSourceEffectV1
	runInvalidCases(t, validSourceEffect, effect.Validate, map[string]invalidCase[effect]{
		"unsafe revision":  {"JavaScript-safe", func(e *effect) { e.PriceRevision = 1 << 53 }},
		"amount":           {"expectedAmount: ", func(e *effect) { e.ExpectedAmount = "1" }},
		"too many assets":  {"maximum item count 100", func(e *effect) { e.AssetIDs = make([]string, 101) }},
		"asset ID":         {"assetIDs[0]", func(e *effect) { e.AssetIDs[0] = "" }},
		"duplicate asset":  {"duplicate ID \"home1\"", func(e *effect) { e.AssetIDs = []string{"home1", "home1"} }},
		"duplicate link":   {"duplicate contactID", func(e *effect) { e.ContactLinks = append(e.ContactLinks, e.ContactLinks[0]) }},
		"duplicate role":   {"duplicate role", func(e *effect) { e.ContactLinks[0].Roles = []string{"payer", "payer"} }},
		"contact ID":       {"contactLinks[0]: ", func(e *effect) { e.ContactLinks[0].ContactID = "" }},
		"too many roles":   {"maximum item count 32", func(e *effect) { e.ContactLinks[0].Roles = make([]string, 33) }},
		"empty role":       {"roles[0] is invalid", func(e *effect) { e.ContactLinks[0].Roles[0] = "" }},
		"direction":        {"direction is invalid", func(e *effect) { e.Direction = "gift" }},
		"temporal basis":   {"temporalBasis is invalid", func(e *effect) { e.TemporalBasis = "forever" }},
		"no period":        {"economicPeriod is required", func(e *effect) { e.EconomicPeriod = nil }},
		"period":           {"period.startDate", func(e *effect) { e.EconomicPeriod.StartDate = "" }},
		"attribution many": {"contactAttributions exceeds", func(e *effect) { e.ContactAttributions = make([]SourceAttributionV1, 101) }},
		"attribution ID":   {"contactAttributions[0]: ", func(e *effect) { e.ContactAttributions[0].ID = "" }},
		"attribution dup":  {"duplicate ID", func(e *effect) { e.ContactAttributions[1].ID = "child1" }},
		"attribution over": {"contactAttributions[1] amount", func(e *effect) { e.ContactAttributions[1].Amount = "50.01" }},
		"attribution less": {"must total expectedAmount", func(e *effect) { e.ContactAttributions[1].Amount = "49.99" }},
		"asset attributed": {"assetAttributions must total", func(e *effect) { e.AssetAttributions = []SourceAttributionV1{{ID: "home1", Amount: "1.00"}} }},
	})
}

func TestBillV1InvalidCases(t *testing.T) {
	type bill = BillV1
	valid := func() bill { return appliedBillResponse().Bill }
	attention := func(b *bill, code *BillAttentionCode) {
		b.Debtus, b.Posting.Receipt = nil, nil
		b.Posting.Status, b.Posting.AttentionCode = PostingStatusAttention, code
	}
	tooManyIDs := make([]string, MaxObligationIDsPerLine+1)
	runInvalidCases(t, valid, bill.Validate, map[string]invalidCase[bill]{
		"request":          {"unsupported billKind", func(b *bill) { b.BillKind = "" }},
		"too many effects": {"maximum item count 100", func(b *bill) { b.ResolvedSourceEffects = make([]ResolvedSourceEffectV1, 101) }},
		"effect":           {"resolvedSourceEffects[0]", func(b *bill) { b.ResolvedSourceEffects = make([]ResolvedSourceEffectV1, 1) }},
		"effect overflow": {"sum overflows", func(b *bill) {
			b.ResolvedSourceEffects = []ResolvedSourceEffectV1{
				{PriceID: "a", PriceRevision: 1, ExpectedAmount: "92233720368547758.07"}, {PriceID: "b", PriceRevision: 1, ExpectedAmount: "0.01"},
			}
		}},
		"effect without occurrence": {"require recurringOccurrence", func(b *bill) {
			b.RecurringOccurrence = nil
			b.ResolvedSourceEffects = []ResolvedSourceEffectV1{{PriceID: "a", PriceRevision: 1, ExpectedAmount: "80.00"}}
		}},
		"effect without baseline": {"require recurringOccurrence expectedAmount", func(b *bill) {
			b.RecurringOccurrence.ExpectedAmount, b.RecurringOccurrence.ExpectedComparison = nil, ""
			b.ResolvedSourceEffects = []ResolvedSourceEffectV1{{PriceID: "a", PriceRevision: 1, ExpectedAmount: "80.00"}}
		}},
		"revision format": {"canonical positive integer", func(b *bill) { b.Revision = "01" }},
		"revision range":  {"unsigned 64-bit", func(b *bill) { b.Revision = "18446744073709551616" }},
		"created at":      {"createdAt must be an RFC 3339", func(b *bill) { b.CreatedAt = "" }},
		"updated before":  {"must not precede createdAt", func(b *bill) { b.UpdatedAt = "2026-09-05T11:59:59Z" }},

		"operation key":         {"posting.operationKey", func(b *bill) { b.Posting.OperationKey = "" }},
		"digest length":         {"lowercase SHA-256", func(b *bill) { b.Posting.InputDigest = "aa" }},
		"digest case":           {"lowercase SHA-256", func(b *bill) { b.Posting.InputDigest = strings.Repeat("A", 64) }},
		"posting status":        {"unsupported posting status", func(b *bill) { b.Posting.Status = "done" }},
		"pending with receipt":  {"pending posting cannot contain", func(b *bill) { b.Posting.Status = PostingStatusPending }},
		"applied no receipt":    {"requires a receipt", func(b *bill) { b.Posting.Receipt = nil }},
		"attention no code":     {"one supported attentionCode", func(b *bill) { attention(b, nil) }},
		"debtus before applied": {"requires applied posting", func(b *bill) { b.Posting.Status, b.Posting.Receipt = PostingStatusPosting, nil }},

		"receipt ID":    {"receiptID", func(b *bill) { b.Posting.Receipt.ReceiptID = "" }},
		"receipt lines": {"obligationLines exceed 256", func(b *bill) { b.Posting.Receipt.ObligationLines = make([]DebtusReceiptLineV1, 257) }},
		"receipt line":  {"obligationLines[0].lineID", func(b *bill) { b.Posting.Receipt.ObligationLines[0].LineID = "" }},
		"repeated line": {"repeats lineID", func(b *bill) {
			b.Posting.Receipt.ObligationLines = append(b.Posting.Receipt.ObligationLines, b.Posting.Receipt.ObligationLines[0])
		}},
		"receipt no IDs":     {"obligationIDs must contain 1 to 256", func(b *bill) { b.Posting.Receipt.ObligationLines[0].ObligationIDs = nil }},
		"receipt empty ID":   {"obligationID is empty", func(b *bill) { b.Posting.Receipt.ObligationLines[0].ObligationIDs = []string{""} }},
		"receipt repeats ID": {"repeats obligationID", func(b *bill) { b.Posting.Receipt.ObligationLines[0].ObligationIDs = []string{"o", "o"} }},

		"debtus status":       {"unsupported Debtus settlement status", func(b *bill) { b.Debtus.Status = "" }},
		"debtus obligations":  {"Debtus obligations exceed", func(b *bill) { b.Debtus.Obligations = make([]DebtusObligationV1, 257) }},
		"debtus target":       {"does not match the Splitus bill source", func(b *bill) { b.Debtus.SettlementTarget.Route = "" }},
		"debtus target line":  {"cannot name an obligation line", func(b *bill) { b.Debtus.SettlementTarget.LineID = ptr("l") }},
		"debtus repeats line": {"Debtus status repeats lineID", func(b *bill) { b.Debtus.Obligations = append(b.Debtus.Obligations, b.Debtus.Obligations[0]) }},
		"obligation line":     {"obligation 0: ", func(b *bill) { b.Debtus.Obligations[0].LineID = "" }},
		"obligation many IDs": {"obligationIDs must contain", func(b *bill) { b.Debtus.Obligations[0].ObligationIDs = tooManyIDs }},
		"obligation empty ID": {"obligationID is empty", func(b *bill) { b.Debtus.Obligations[0].ObligationIDs = []string{""} }},
		"obligation dup ID":   {"duplicate obligationID", func(b *bill) { b.Debtus.Obligations[0].ObligationIDs = []string{"o", "o"} }},
		"debtor":              {"debtorContactID", func(b *bill) { b.Debtus.Obligations[0].DebtorContactID = "" }},
		"creditor":            {"creditorContactID", func(b *bill) { b.Debtus.Obligations[0].CreditorContactID = "" }},
		"same party":          {"must differ", func(b *bill) { b.Debtus.Obligations[0].CreditorContactID = "bea-contact" }},
		"other currency":      {"currency differs", func(b *bill) { b.Debtus.Obligations[0].Currency = CurrencyUSD }},
		"zero principal":      {"principalAmount must be positive", func(b *bill) { b.Debtus.Obligations[0].PrincipalAmount = "0.00" }},
		"repaid amount":       {"repaidAmount: ", func(b *bill) { b.Debtus.Obligations[0].RepaidAmount = "" }},
		"obligation status":   {"unsupported obligation settlement status", func(b *bill) { b.Debtus.Obligations[0].Status = "" }},
		"obligation target":   {"mismatched lineID", func(b *bill) { b.Debtus.Obligations[0].SettlementTarget.LineID = nil }},
		"extra obligation ID": {"exactly match", func(b *bill) { b.Debtus.Obligations[0].ObligationIDs = []string{"debt-bea-alex", "extra"} }},
	})

	t.Run("supported attention", func(t *testing.T) {
		b := valid()
		attention(&b, ptr(BillAttentionSourceConflict))
		if err := b.Validate(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestBillResponsesRequireSupportedVersion(t *testing.T) {
	bill := appliedBillResponse().Bill
	if err := (GetBillV1Response{ContractVersion: 1, Bill: bill}).Validate(); err != nil {
		t.Fatal(err)
	}
	assertRejected(t, GetBillV1Response{Bill: bill}.Validate(), "contract version")
	assertRejected(t, CreateBillV1Response{Bill: bill}.Validate(), "contract version")
}

func TestGetBillV1RequestInvalidCases(t *testing.T) {
	type request = GetBillV1Request
	valid := func() request { return request{ContractVersion: 1, SpaceID: "s1", BillID: "b1"} }
	runInvalidCases(t, valid, request.Validate, map[string]invalidCase[request]{
		"version": {"contract version", func(r *request) { r.ContractVersion = 0 }},
		"space":   {"spaceID", func(r *request) { r.SpaceID = "" }},
		"bill":    {"billID", func(r *request) { r.BillID = "" }},
	})
}

func validUtilityItem() BillListItemV1 {
	return BillListItemV1{
		ContractVersion: 1, SpaceID: "s1", BillID: "b1", Title: ptr("Power"),
		BillKind: BillKindUtility, UtilityKind: ptr(UtilityKindGas), Period: &BillingPeriodV1{StartDate: "2026-08-01", EndDate: "2026-08-31"},
		Currency: CurrencyGBP, ActualAmount: "90.00", OwnPaidAmount: "0.00", OwnOwedAmount: "30.00",
		PostingStatus: PostingStatusApplied, DebtusSettlementStatus: ptr(DebtusSettlementStatusSettled), CreatedAt: "2026-09-05T12:00:00Z",
	}
}

func TestBillListItemV1InvalidCases(t *testing.T) {
	type item = BillListItemV1
	runInvalidCases(t, validUtilityItem, item.Validate, map[string]invalidCase[item]{
		"version":        {"contract version", func(i *item) { i.ContractVersion = 0 }},
		"space":          {"spaceID", func(i *item) { i.SpaceID = "" }},
		"bill":           {"billID", func(i *item) { i.BillID = "" }},
		"title":          {"title", func(i *item) { i.Title = ptr("") }},
		"kind":           {"unsupported billKind", func(i *item) { i.BillKind = "" }},
		"utility period": {"require utilityKind and period", func(i *item) { i.Period = nil }},
		// Regression: this dereferenced the missing period and panicked.
		"general with utility kind only": {"utilityKind requires period", func(i *item) { i.BillKind, i.Period = BillKindGeneral, nil }},
		"utility kind":                   {"unsupported utilityKind", func(i *item) { i.UtilityKind = ptr(UtilityKind("coal")) }},
		"currency":                       {"unsupported Splitus currency", func(i *item) { i.Currency = "" }},
		"actual":                         {"actualAmount must be positive", func(i *item) { i.ActualAmount = "0.00" }},
		"own paid":                       {"ownPaidAmount", func(i *item) { i.OwnPaidAmount = "" }},
		"own owed":                       {"ownOwedAmount", func(i *item) { i.OwnOwedAmount = "" }},
		"posting":                        {"unsupported postingStatus", func(i *item) { i.PostingStatus = "" }},
		"settlement":                     {"unsupported Debtus settlement", func(i *item) { i.DebtusSettlementStatus = ptr(DebtusSettlementStatus("")) }},
		"settlement early":               {"requires applied posting", func(i *item) { i.PostingStatus = PostingStatusPending }},
		"created at":                     {"createdAt", func(i *item) { i.CreatedAt = "yesterday" }},
	})
}

func TestListBillsV1RequestInvalidCases(t *testing.T) {
	type request = ListBillsV1Request
	valid := func() request {
		return request{ContractVersion: 1, SpaceID: "s1", PageSize: 1, Cursor: ptr("next"), UtilityKind: ptr(UtilityKindWater), Period: &BillingPeriodV1{StartDate: "2026-08-01", EndDate: "2026-08-01"}}
	}
	runInvalidCases(t, valid, request.Validate, map[string]invalidCase[request]{
		"version": {"contract version", func(r *request) { r.ContractVersion = 0 }},
		"space":   {"spaceID", func(r *request) { r.SpaceID = "" }},
		"cursor":  {"cursor", func(r *request) { r.Cursor = ptr("") }},
		"utility": {"unsupported utilityKind", func(r *request) { r.UtilityKind = ptr(UtilityKind("")) }},
		"period":  {"must not precede", func(r *request) { r.Period.EndDate = "2026-07-31" }},
	})
}

func TestListBillsV1ResponseInvalidCases(t *testing.T) {
	type response = ListBillsV1Response
	valid := func() response {
		return response{ContractVersion: 1, PageSize: 2, Items: []BillListItemV1{validUtilityItem()}, NextCursor: ptr("next")}
	}
	runInvalidCases(t, valid, func(r response) error { return r.Validate(2) }, map[string]invalidCase[response]{
		"version":   {"contract version", func(r *response) { r.ContractVersion = 0 }},
		"page size": {"does not match a bounded request", func(r *response) { r.PageSize = 1 }},
		"item":      {"item 0: ", func(r *response) { r.Items[0].BillID = "" }},
		"cursor":    {"nextCursor", func(r *response) { r.NextCursor = ptr("") }},
	})
	last := valid()
	last.NextCursor = nil
	if err := last.Validate(2); err != nil {
		t.Fatalf("last page without a cursor: %v", err)
	}
}

func TestAmountTotalsUseTheFullSignedRange(t *testing.T) {
	if got, err := exact("92233720368547758.07").MinorUnits(); err != nil || got != math.MaxInt64 {
		t.Fatalf("MinorUnits(max) = %d, %v", got, err)
	}
}
