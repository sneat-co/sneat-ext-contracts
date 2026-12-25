package calendariusmodels

import (
	"strings"
	"testing"
)

func spaceParty(spaceID string) FinancialPartyRef {
	return FinancialPartyRef{Kind: FinancialPartyKindSpace, SpaceID: spaceID}
}

func TestFinancialPartyRefInvalidCases(t *testing.T) {
	type ref = FinancialPartyRef
	runInvalidCases(t, func() ref {
		return ref{Kind: FinancialPartyKindContact, SpaceID: "school", ContactID: "teacher"}
	}, ref.Validate, map[string]invalidCase[ref]{
		"kind":               {"kind must be space or contact", func(r *ref) { r.Kind = "asset" }},
		"space":              {"party.spaceID is required", func(r *ref) { r.SpaceID = "" }},
		"contact":            {"party.contactID is required", func(r *ref) { r.ContactID = "" }},
		"Space with contact": {"a Space party cannot name a contact", func(r *ref) { r.Kind = FinancialPartyKindSpace }},
	})
}

// The first invalid ID in declaration order must be reported, on every call.
func TestFinancialRequestsReportTheFirstInvalidID(t *testing.T) {
	for name, c := range map[string]struct {
		err  func() error
		want string
	}{
		"agreement fact":     {FinancialAgreementFact{}.Validate, "ownerSpaceID is required"},
		"save agreement":     {SaveFinancialAgreementRequest{OwnerSpaceID: "school"}.Validate, "reportingSpaceID is required"},
		"confirm agreement":  {ConfirmFinancialAgreementRequest{}.Validate, "reportingSpaceID is required"},
		"agreement charge":   {FinancialAgreementChargeFact{}.Validate, "ownerSpaceID is required"},
		"agreement coverage": {FinancialAgreementCoverageFact{}.Validate, "ownerSpaceID is required"},
		"enrollment":         {ResolveFinancialEnrollmentRequest{}.Validate, "ownerSpaceID is required"},
	} {
		t.Run(name, func(t *testing.T) {
			for range 20 {
				assertRejected(t, c.err(), c.want)
			}
		})
	}
}

func TestAcceptedPriceTermsInvalidCases(t *testing.T) {
	type terms = AcceptedPriceTerms
	runInvalidCases(t, func() terms { return validFinancialAgreement().AcceptedPrice }, terms.Validate, map[string]invalidCase[terms]{
		"price ID": {"priceID is required", func(p *terms) { p.PriceID = "" }},
		"overflow": {"outside supported bounds", func(p *terms) { p.AmountMinor, p.Quantity = MaxJavaScriptSafeInteger, 2 }},
		"currency": {"currency is unsupported", func(p *terms) { p.Currency = "eur" }},
		"term":     {"term is unsupported", func(p *terms) { p.Term.Unit = "fortnight" }},
		"single":   {"single term length must be one", func(p *terms) { p.Term = FinancialCommitmentTerm{Unit: "single", Length: 2} }},
	})
}

func TestFinancialAgreementFactInvalidCases(t *testing.T) {
	type fact = FinancialAgreementFact
	confirmation := func(party FinancialPartyRef) FinancialConfirmation {
		return FinancialConfirmation{Party: party, TermsRevision: 1, ActorUserID: "user", ConfirmedAt: "2026-09-02T10:00:00Z"}
	}
	confirm := func(f *fact, edit func(*FinancialConfirmation)) {
		c := confirmation(f.Payers[0].Party)
		edit(&c)
		f.Confirmations = []FinancialConfirmation{c}
	}
	runInvalidCases(t, validFinancialAgreement, fact.Validate, map[string]invalidCase[fact]{
		"happening":          {"happeningID is not a safe identifier", func(f *fact) { f.HappeningID = "a/b" }},
		"state":              {"revision or state is invalid", func(f *fact) { f.State = "draft" }},
		"terms revision":     {"revision or state is invalid", func(f *fact) { f.TermsRevision = f.Revision + 1 }},
		"side":               {"reportingSpaceSide is invalid", func(f *fact) { f.ReportingSpaceSide = "owner" }},
		"effective from":     {"effective dates are invalid", func(f *fact) { f.EffectiveFromISO = "2026-9-1" }},
		"effective to":       {"effective dates are invalid", func(f *fact) { f.EffectiveToISO = "2026-08-31" }},
		"price":              {"priceID is required", func(f *fact) { f.AcceptedPrice.PriceID = "" }},
		"reporting amount":   {"reporting amount is invalid", func(f *fact) { f.ReportingAmountMinor = 4001 }},
		"no payer":           {"payer and receiver parties are required", func(f *fact) { f.Payers = nil }},
		"party":              {"receiver: financial party kind", func(f *fact) { f.Receivers[0].Party.Kind = "" }},
		"both sides":         {"party appears more than once", func(f *fact) { f.Receivers[0].Party = f.Payers[0].Party }},
		"share above total":  {"receiver shares do not conserve", func(f *fact) { f.Receivers[0].AmountMinor = 4001 }},
		"share below total":  {"payer shares do not equal", func(f *fact) { f.Payers[0].AmountMinor = 3999 }},
		"side without Space": {"not an explicit party on its reported side", func(f *fact) { f.ReportingSpaceSide = FinancialAgreementSideReceiver }},
		"contact share": {"not an explicit party on its reported side", func(f *fact) {
			f.Payers[0].Party.Kind, f.Payers[0].Party.ContactID = FinancialPartyKindContact, "parent"
		}},
		"reported share": {"does not equal the reporting Space party share", func(f *fact) { f.ReportingAmountMinor = 3999 }},
		"contact count":  {"contactAttributions exceeds maximum", func(f *fact) { f.ContactAttributions = make([]FinancialAttribution, MaxFinancialAgreementParties+1) }},
		"contact ID":     {"contactAttributions.id is required", func(f *fact) { f.ContactAttributions[0].ID = "" }},
		"contact amount": {"contactAttributions amount is invalid", func(f *fact) { f.ContactAttributions[0].AmountMinor = 4001 }},
		"contact total":  {"contactAttributions does not conserve", func(f *fact) { f.ContactAttributions[0].AmountMinor = 3999 }},
		"contact duplicate": {"contactAttributions has duplicate ID", func(f *fact) {
			f.ContactAttributions = []FinancialAttribution{{ID: "child", AmountMinor: 2000}, {ID: "child", AmountMinor: 2000}}
		}},
		"second contact amount": {"contactAttributions amount is invalid", func(f *fact) {
			f.ContactAttributions = []FinancialAttribution{{ID: "child-a", AmountMinor: 2000}, {ID: "child-b", AmountMinor: 2001}}
		}},
		"asset total":            {"assetAttributions does not conserve", func(f *fact) { f.AssetAttributions = []FinancialAttribution{{ID: "piano", AmountMinor: 1}} }},
		"nil confirmations":      {"non-nil array", func(f *fact) { f.Confirmations = nil }},
		"too many confirmations": {"exceed agreement parties", func(f *fact) { f.Confirmations = make([]FinancialConfirmation, 3) }},
		"confirmation party":     {"confirmations[0]: financial party kind", func(f *fact) { confirm(f, func(c *FinancialConfirmation) { c.Party.Kind = "" }) }},
		"confirmation terms":     {"not bound to this terms revision", func(f *fact) { confirm(f, func(c *FinancialConfirmation) { c.TermsRevision = 2 }) }},
		"confirmed at":           {"confirmedAt is invalid", func(f *fact) { confirm(f, func(c *FinancialConfirmation) { c.ConfirmedAt = "yesterday" }) }},
		"revoked at":             {"revokedAt is invalid", func(f *fact) { confirm(f, func(c *FinancialConfirmation) { c.RevokedAt = "2026-09-01T10:00:00Z" }) }},
		"nonparty":               {"confirmations[0] references a nonparty", func(f *fact) { confirm(f, func(c *FinancialConfirmation) { c.Party.SpaceID = "stranger" }) }},
		"duplicate confirmation": {"confirmations contains duplicate party", func(f *fact) {
			c := confirmation(f.Payers[0].Party)
			f.Confirmations = []FinancialConfirmation{c, c}
		}},
		"unconfirmed party": {"lacks active evidence for every party", func(f *fact) {
			f.State = FinancialAgreementStateConfirmed
			confirm(f, func(*FinancialConfirmation) {})
		}},
		"revoked party": {"lacks active evidence for every party", func(f *fact) {
			f.State = FinancialAgreementStateConfirmed
			f.Confirmations = []FinancialConfirmation{confirmation(f.Payers[0].Party), confirmation(f.Receivers[0].Party)}
			f.Confirmations[1].RevokedAt = "2026-09-03T10:00:00Z"
		}},
		"provenance": {"must disclose provenance", func(f *fact) { f.ExternallyRecorded = false }},
	})
}

func TestFinancialAgreementReceiverView(t *testing.T) {
	value := validFinancialAgreement()
	value.ReportingSpaceID, value.ReportingSpaceSide = "school", FinancialAgreementSideReceiver
	if err := value.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFinancialAgreementListRequestInvalidCases(t *testing.T) {
	type request = FinancialAgreementListRequest
	runInvalidCases(t, func() request {
		return request{OwnerSpaceID: "school", HappeningID: "music", PageSize: MaxFinancialAgreementPageSize, Cursor: "next"}
	}, request.Validate, map[string]invalidCase[request]{
		"owner":     {"ownerSpaceID is required", func(r *request) { r.OwnerSpaceID = "" }},
		"happening": {"happeningID is required", func(r *request) { r.HappeningID = "" }},
		"page":      {"agreement list page is invalid", func(r *request) { r.PageSize++ }},
		"cursor":    {"agreement cursor is invalid", func(r *request) { r.Cursor = "a\nb" }},
	})
}

func TestFinancialAgreementQueryInvalidCases(t *testing.T) {
	type query = FinancialAgreementQuery
	runInvalidCases(t, func() query {
		return query{ReportingSpaceID: "family", FromMonthISO: "2026-09", Months: MaxFinancialCommitmentMonths, PageSize: MaxFinancialAgreementPageSize}
	}, query.Validate, map[string]invalidCase[query]{
		"space":     {"reportingSpaceID is required", func(q *query) { q.ReportingSpaceID = "" }},
		"month":     {"query window is invalid", func(q *query) { q.FromMonthISO = "2026-13" }},
		"months":    {"query window is invalid", func(q *query) { q.Months++ }},
		"last year": {"query window or page is invalid", func(q *query) { q.FromMonthISO, q.Months = "9999-12", 2 }},
		"page":      {"query window or page is invalid", func(q *query) { q.PageSize = 0 }},
		"cursor":    {"agreement cursor is invalid", func(q *query) { q.Cursor = invalidUTF8 }},
	})
}

func TestFinancialAgreementResultInvalidCases(t *testing.T) {
	type result = FinancialAgreementResult
	runInvalidCases(t, func() result {
		return result{Agreements: []FinancialAgreementFact{validFinancialAgreement()}, SnapshotConsistent: true}
	}, result.Validate, map[string]invalidCase[result]{
		"nil agreements":  {"paging is invalid", func(r *result) { r.Agreements = nil }},
		"cursor mismatch": {"paging is invalid", func(r *result) { r.HasMore = true }},
		"cursor":          {"agreement cursor is invalid", func(r *result) { r.HasMore, r.NextCursor = true, " next" }},
		"reason":          {"incompleteReason is invalid", func(r *result) { r.IncompleteReason = "timeout" }},
		"completeness":    {"completeness is invalid", func(r *result) { r.IncompleteReason = "query_limit" }},
		"multi-page":      {"cannot claim snapshot consistency", func(r *result) { r.HasMore, r.NextCursor = true, "next" }},
		"agreement":       {"agreements[0]: ownerSpaceID", func(r *result) { r.Agreements[0].OwnerSpaceID = "" }},
		"duplicate":       {"duplicate owner agreement identity", func(r *result) { r.Agreements = append(r.Agreements, r.Agreements[0]) }},
	})
}

func validSaveAgreementRequest() SaveFinancialAgreementRequest {
	return SaveFinancialAgreementRequest{
		OwnerSpaceID: "school", ReportingSpaceID: "family", AgreementID: "deal-1", EnrollmentID: "child-a", HappeningID: "music", PriceID: "monthly",
		Quantity: 1, OperationID: "op-1", State: FinancialAgreementStateOffered, ReportingSpaceSide: FinancialAgreementSidePayer,
		Payers:              []FinancialPartyWeight{{Party: spaceParty("family"), Shares: 1}},
		Receivers:           []FinancialPartyWeight{{Party: spaceParty("school"), Shares: 1}},
		ContactAttributions: []FinancialAttributionWeight{{ID: "child-a", Shares: 1}}, EffectiveFromISO: "2026-09-01", EffectiveToISO: "2026-09-01",
	}
}

func TestSaveFinancialAgreementRequestInvalidCases(t *testing.T) {
	type request = SaveFinancialAgreementRequest
	runInvalidCases(t, validSaveAgreementRequest, request.Validate, map[string]invalidCase[request]{
		"operation":         {"operationID is required", func(r *request) { r.OperationID = "" }},
		"quantity":          {"revisions or quantity", func(r *request) { r.Quantity = 0 }},
		"state":             {"must be offered or recorded_external", func(r *request) { r.State = FinancialAgreementStateConfirmed }},
		"side":              {"reportingSpaceSide is invalid", func(r *request) { r.ReportingSpaceSide = "" }},
		"dates":             {"dates or reason are invalid", func(r *request) { r.EffectiveToISO = "2026-08-31" }},
		"reason":            {"dates or reason are invalid", func(r *request) { r.Reason = strings.Repeat("a", 501) }},
		"no payers":         {"payers are required and bounded", func(r *request) { r.Payers = nil }},
		"no receivers":      {"receivers are required and bounded", func(r *request) { r.Receivers = nil }},
		"payer party":       {"financial party kind", func(r *request) { r.Payers[0].Party.Kind = "" }},
		"payer duplicate":   {"payers has a duplicate party", func(r *request) { r.Payers = append(r.Payers, r.Payers[0]) }},
		"payer shares":      {"payers shares are invalid", func(r *request) { r.Payers[0].Shares = 0 }},
		"both sides":        {"appears on both payer and receiver sides", func(r *request) { r.Receivers[0].Party = r.Payers[0].Party }},
		"wrong side":        {"not an explicit party on its reported side", func(r *request) { r.ReportingSpaceSide = FinancialAgreementSideReceiver }},
		"unknown reporter":  {"not an explicit party on its reported side", func(r *request) { r.ReportingSpaceID = "stranger" }},
		"contact shares":    {"contactAttributions shares are invalid", func(r *request) { r.ContactAttributions[0].Shares = 0 }},
		"contact ID":        {"contactAttributions.id is required", func(r *request) { r.ContactAttributions[0].ID = "" }},
		"contact duplicate": {"contactAttributions has duplicate ID", func(r *request) { r.ContactAttributions = append(r.ContactAttributions, r.ContactAttributions[0]) }},
		"asset count": {"assetAttributions exceeds maximum", func(r *request) {
			r.AssetAttributions = make([]FinancialAttributionWeight, MaxFinancialAgreementParties+1)
		}},
	})
}

func TestRevokeFinancialAgreementGrantRequestInvalidCases(t *testing.T) {
	type request = RevokeFinancialAgreementGrantRequest
	runInvalidCases(t, func() request {
		return request{ReportingSpaceID: "family", OwnerSpaceID: "school", AgreementID: "deal-1", ExpectedRevision: 2, TermsRevision: 1, OperationID: "op-3", Party: spaceParty("family")}
	}, request.Validate, map[string]invalidCase[request]{
		"operation":      {"operationID is required", func(r *request) { r.OperationID = "" }},
		"terms revision": {"agreement or terms revision is invalid", func(r *request) { r.TermsRevision = 3 }},
		"party":          {"financial party kind", func(r *request) { r.Party.Kind = "" }},
		"reason":         {"reason exceeds maximum length", func(r *request) { r.Reason = strings.Repeat("a", 501) }},
	})
}

func wholeHappeningScope() *FinancialEnrollmentScope {
	return &FinancialEnrollmentScope{Kind: FinancialEnrollmentScopeWholeHappening, Subjects: []FinancialEnrollmentSubjectRef{}}
}

func validAgreementCharge() FinancialAgreementChargeFact {
	return FinancialAgreementChargeFact{
		OwnerSpaceID: "school", ReportingSpaceID: "family", AgreementID: "agreement1", EnrollmentID: "enrollment1",
		EnrollmentScope: wholeHappeningScope(), HappeningID: "music", Title: "Music lessons",
		AgreementRevision: 1, TermsRevision: 1, ChargeID: "charge1", Direction: FinancialChargeDirectionExpense,
		AmountMinor: ptr[int64](4000), Currency: "EUR",
		EconomicPeriod: FinancialChargePeriod{StartDate: "2026-09-01", EndDate: "2026-09-30"},
		TemporalBasis:  FinancialChargeBasisContractPeriod, BillingTiming: FinancialChargeBillingKnownDue, DueDate: "2026-09-15",
		OwnerTimezone: "Europe/Dublin", InvoiceReconciliationEligible: true,
		AcceptedPrice:       validFinancialAgreement().AcceptedPrice,
		ContactAttributions: []FinancialAttribution{}, AssetAttributions: []FinancialAttribution{},
		Status: FinancialChargeStatusAvailable, Diagnostics: []string{},
	}
}

func TestFinancialAgreementChargeFactInvalidCases(t *testing.T) {
	type fact = FinancialAgreementChargeFact
	runInvalidCases(t, validAgreementCharge, fact.Validate, map[string]invalidCase[fact]{
		"charge ID":         {"chargeID is required", func(f *fact) { f.ChargeID = "" }},
		"nil diagnostics":   {"charge metadata is invalid", func(f *fact) { f.Diagnostics = nil }},
		"price":             {"priceID is required", func(f *fact) { f.AcceptedPrice.PriceID = "" }},
		"scope":             {"enrollment scope: financial enrollment scope kind", func(f *fact) { f.EnrollmentScope.Kind = "" }},
		"currency":          {"currency or period is invalid", func(f *fact) { f.Currency = "USD" }},
		"period":            {"currency or period is invalid", func(f *fact) { f.EconomicPeriod.EndDate = "2026-08-31" }},
		"timezone":          {"owner timezone is invalid", func(f *fact) { f.OwnerTimezone = "Mars/Olympus" }},
		"billing":           {"billing timing is invalid", func(f *fact) { f.BillingTiming = "" }},
		"known due":         {"known billing timing requires dueDate", func(f *fact) { f.DueDate = "" }},
		"unknown due":       {"unknown billing timing cannot assert dueDate", func(f *fact) { f.BillingTiming = FinancialChargeBillingUnknown }},
		"normalized":        {"normalized service cost cannot reconcile", func(f *fact) { f.TemporalBasis = FinancialChargeBasisNormalized }},
		"basis":             {"temporal basis is invalid", func(f *fact) { f.TemporalBasis = "" }},
		"zero amount":       {"available financial agreement charge is invalid", func(f *fact) { *f.AmountMinor = 0 }},
		"direction":         {"available financial agreement charge is invalid", func(f *fact) { f.Direction = "gift" }},
		"contact amount":    {"contactAttributions amount is invalid", func(f *fact) { f.ContactAttributions = []FinancialAttribution{{ID: "a", AmountMinor: 4001}} }},
		"asset total":       {"assetAttributions does not conserve", func(f *fact) { f.AssetAttributions = []FinancialAttribution{{ID: "a", AmountMinor: 1}} }},
		"unavailable value": {"unavailable financial agreement charge is invalid", func(f *fact) { f.Status = FinancialChargeStatusUnavailable }},
	})
}

func validAgreementCoverage() FinancialAgreementCoverageFact {
	return FinancialAgreementCoverageFact{
		OwnerSpaceID: "school", ReportingSpaceID: "family", AgreementID: "agreement1", EnrollmentID: "enrollment1",
		EnrollmentScope: wholeHappeningScope(), HappeningID: "music", State: FinancialAgreementStateConfirmed,
		EffectiveFromISO: "2026-09-01", EffectiveToISO: "2026-09-30", Verified: true,
	}
}

func TestFinancialAgreementChargePageInvalidCases(t *testing.T) {
	type page = FinancialAgreementChargePage
	runInvalidCases(t, func() page {
		return page{Charges: []FinancialAgreementChargeFact{validAgreementCharge()}, Coverages: []FinancialAgreementCoverageFact{validAgreementCoverage()}, IncompleteReason: "query_limit"}
	}, page.Validate, map[string]invalidCase[page]{
		"nil charges":        {"page metadata is invalid", func(p *page) { p.Charges = nil }},
		"missing reason":     {"page metadata is invalid", func(p *page) { p.IncompleteReason = "" }},
		"charge":             {"charges[0]: chargeID is required", func(p *page) { p.Charges[0].ChargeID = "" }},
		"coverage ID":        {"coverages[0]: happeningID is required", func(p *page) { p.Coverages[0].HappeningID = "" }},
		"coverage unproven":  {"agreement coverage is invalid", func(p *page) { p.Coverages[0].Verified = false }},
		"coverage from":      {"agreement coverage is invalid", func(p *page) { p.Coverages[0].EffectiveFromISO = "" }},
		"coverage to":        {"agreement coverage is invalid", func(p *page) { p.Coverages[0].EffectiveToISO = "2026-08-31" }},
		"coverage scope":     {"coverage scope: financial enrollment scope kind", func(p *page) { p.Coverages[0].EnrollmentScope.Kind = "" }},
		"coverage unsettled": {"coverage state is invalid", func(p *page) { p.Coverages[0].State = FinancialAgreementStateOffered }},
	})
}

func TestFinancialAgreementChargeQueryInvalidCases(t *testing.T) {
	type query = FinancialAgreementChargeQuery
	runInvalidCases(t, func() query {
		return query{ReportingSpaceID: "family", FromMonthISO: "2026-09", Months: 12, PageSize: MaxFinancialAgreementChargePageSize}
	}, query.Validate, map[string]invalidCase[query]{
		"space":  {"reportingSpaceID is required", func(q *query) { q.ReportingSpaceID = "" }},
		"window": {"charge window is invalid", func(q *query) { q.Months = 13 }},
		"page":   {"charge page is invalid", func(q *query) { q.PageSize++ }},
	})
}

func validCommitmentFact() FinancialCommitmentFact {
	return FinancialCommitmentFact{
		SpaceID: "space1", HappeningID: "h1", Title: "Utility",
		ActiveFromISO: "2026-02-28", ActiveToISO: "2026-09-30", AssetIDs: []string{"property1"},
		ContactLinks: []FinancialCommitmentContactLink{{ContactID: "alice", Roles: []string{"participant"}}},
		Prices: []FinancialCommitmentPriceFact{{
			PriceID: "p1", AmountMinor: 12000, Currency: "EUR", ExpenseQuantity: 1, Term: FinancialCommitmentTerm{Unit: "month", Length: 1},
			Periods: []FinancialCommitmentPeriodFact{
				{OccurrenceID: "month:2026-08", PeriodStartDate: "2026-08-01", PeriodEndDate: "2026-08-31"},
				{OccurrenceID: "month:2026-09", PeriodStartDate: "2026-09-01", PeriodEndDate: "2026-09-30"},
			},
		}},
		Occurrences: []FinancialCommitmentOccurrenceFact{{OccurrenceID: "o1", ScheduledDate: "2026-09-01", EffectiveDate: "2026-09-02"}},
	}
}

func TestFinancialCommitmentQueryInvalidCases(t *testing.T) {
	type query = FinancialCommitmentQuery
	runInvalidCases(t, func() query {
		return query{SpaceID: "space1", FromMonthISO: "2026-09", Months: 12, PageSize: 64}
	}, query.Validate, map[string]invalidCase[query]{
		"reserved ID": {"spaceID is not a safe identifier", func(q *query) { q.SpaceID = "__space__" }},
		"control ID":  {"spaceID contains a control character", func(q *query) { q.SpaceID = "space\x00" }},
		"month":       {"fromMonthISO must be a real", func(q *query) { q.FromMonthISO = "2026-13" }},
		"months":      {"months must be between 1 and 12", func(q *query) { q.Months = 13 }},
		"last year":   {"exceeds year 9999", func(q *query) { q.FromMonthISO = "9999-12" }},
		"page":        {"pageSize must be between 1 and 64", func(q *query) { q.PageSize = 65 }},
		"cursor":      {"cursor must be an opaque", func(q *query) { q.Cursor = strings.Repeat("a", MaxFinancialCommitmentCursorBytes+1) }},
	})
}

func TestFinancialCommitmentPageInvalidCases(t *testing.T) {
	type page = FinancialCommitmentPage
	runInvalidCases(t, func() page { return page{Facts: []FinancialCommitmentFact{validCommitmentFact()}} }, page.Validate, map[string]invalidCase[page]{
		"nil facts":       {"facts must be a non-nil array", func(p *page) { p.Facts = nil }},
		"facts count":     {"facts exceeds maximum", func(p *page) { p.Facts = make([]FinancialCommitmentFact, MaxFinancialCommitmentPageSize+1) }},
		"cursor mismatch": {"hasMore and nextCursor are inconsistent", func(p *page) { p.HasMore = true }},
		"reason":          {"unsupported incompleteReason", func(p *page) { p.IncompleteReason = "timeout" }},
		"cursor":          {"nextCursor is invalid", func(p *page) { p.HasMore, p.NextCursor = true, " padded " }},
		"fact":            {"facts[0]: spaceID is required", func(p *page) { p.Facts[0].SpaceID = "" }},
		"duplicate":       {"duplicate Space and happening identity", func(p *page) { p.Facts = append(p.Facts, p.Facts[0]) }},
	})
}

func TestFinancialCommitmentFactInvalidCases(t *testing.T) {
	type fact = FinancialCommitmentFact
	runInvalidCases(t, validCommitmentFact, fact.Validate, map[string]invalidCase[fact]{
		"happening":       {"happeningID is not a safe identifier", func(f *fact) { f.HappeningID = "a/b" }},
		"title":           {"title is required", func(f *fact) { f.Title = " " }},
		"price revision":  {"priceRevision must be", func(f *fact) { f.PriceRevision = -1 }},
		"nil prices":      {"prices and occurrences must be non-nil", func(f *fact) { f.Prices = nil }},
		"nil occurrences": {"prices and occurrences must be non-nil", func(f *fact) { f.Occurrences = nil }},
		"occurrence count": {"occurrences exceeds maximum", func(f *fact) {
			f.Occurrences = make([]FinancialCommitmentOccurrenceFact, MaxFinancialCommitmentOccurrencesPerFact+1)
		}},
		"incomplete below cap": {"requires the exact per-fact cap", func(f *fact) { f.OccurrencesIncompleteReason = "occurrence_limit" }},
		"incomplete reason": {"unsupported occurrencesIncompleteReason", func(f *fact) {
			f.Occurrences = make([]FinancialCommitmentOccurrenceFact, MaxFinancialCommitmentOccurrencesPerFact)
			f.OccurrencesIncompleteReason = "timeout"
		}},
		"active date":              {"active bounds must be real ISO dates", func(f *fact) { f.ActiveFromISO = "2026-02-31" }},
		"active order":             {"must not be after activeToISO", func(f *fact) { f.ActiveToISO = "2026-02-27" }},
		"asset ID":                 {"assetIDs[0] is required", func(f *fact) { f.AssetIDs[0] = "" }},
		"asset duplicate":          {`assetIDs contains duplicate ID "property1"`, func(f *fact) { f.AssetIDs = []string{"property1", "property1"} }},
		"contact ID":               {"contactLinks[0].contactID is required", func(f *fact) { f.ContactLinks[0].ContactID = "" }},
		"contact duplicate":        {`contactLinks contains duplicate contactID "alice"`, func(f *fact) { f.ContactLinks = append(f.ContactLinks, f.ContactLinks[0]) }},
		"contact role":             {"contactLinks[0].roles[0] is invalid", func(f *fact) { f.ContactLinks[0].Roles[0] = " payer" }},
		"contact role duplicate":   {`contactLinks[0].roles contains duplicate role "payer"`, func(f *fact) { f.ContactLinks[0].Roles = []string{"payer", "payer"} }},
		"not an expense":           {"prices[0] is not an expense", func(f *fact) { f.Prices[0].ExpenseQuantity = 0 }},
		"price duplicate":          {`duplicate priceID "p1"`, func(f *fact) { f.Prices = append(f.Prices, f.Prices[0]) }},
		"price ID":                 {"prices[0]: priceID is required", func(f *fact) { f.Prices[0].PriceID = "" }},
		"price fields":             {"price fields are invalid", func(f *fact) { f.Prices[0].AmountMinor = -1 }},
		"nil periods":              {"periods must be a non-nil array", func(f *fact) { f.Prices[0].Periods = nil }},
		"period count":             {"periods exceeds maximum 12", func(f *fact) { f.Prices[0].Periods = make([]FinancialCommitmentPeriodFact, 13) }},
		"period ID":                {"periods[0]: occurrenceID is required", func(f *fact) { f.Prices[0].Periods[0].OccurrenceID = "" }},
		"period date":              {"period bounds must be real ISO dates", func(f *fact) { f.Prices[0].Periods[0].PeriodStartDate = "2026-8-1" }},
		"partial month":            {"must cover exactly one calendar month", func(f *fact) { f.Prices[0].Periods[0].PeriodEndDate = "2026-08-30" }},
		"period duplicate":         {`periods contains duplicate occurrenceID "month:2026-08"`, func(f *fact) { f.Prices[0].Periods[1].OccurrenceID = "month:2026-08" }},
		"period order":             {"strictly ascending and non-overlapping", func(f *fact) { p := f.Prices[0].Periods; p[0], p[1] = p[1], p[0] }},
		"occurrence ID":            {"occurrences[0]: occurrenceID is required", func(f *fact) { f.Occurrences[0].OccurrenceID = "" }},
		"occurrence date":          {"occurrences[0] identity and dates are required", func(f *fact) { f.Occurrences[0].EffectiveDate = "" }},
		"cancellation effect":      {"occurrences[0] financial effect is invalid", func(f *fact) { f.Occurrences[0].CancellationFinancialEffect = "waived" }},
		"occurrence duplicate":     {`duplicate occurrenceID "o1"`, func(f *fact) { f.Occurrences = append(f.Occurrences, f.Occurrences[0]) }},
		"occurrence contact links": {"occurrences[0].contactLinks[0].contactID is required", func(f *fact) { f.Occurrences[0].ContactLinks = make([]FinancialCommitmentContactLink, 1) }},
	})
}

func TestFinancialEnrollmentScopeInvalidCases(t *testing.T) {
	type scope = FinancialEnrollmentScope
	runInvalidCases(t, func() scope {
		return scope{Kind: FinancialEnrollmentScopeSubjects, Subjects: []FinancialEnrollmentSubjectRef{
			{ExtensionID: FinancialEnrollmentSubjectAssetus, EntityID: "piano"}, {ExtensionID: FinancialEnrollmentSubjectContactus, EntityID: "child"},
		}}
	}, scope.Validate, map[string]invalidCase[scope]{
		"nil subjects":      {"must be a bounded array", func(s *scope) { s.Subjects = nil }},
		"whole with some":   {"whole-happening enrollment cannot name subjects", func(s *scope) { s.Kind = FinancialEnrollmentScopeWholeHappening }},
		"no subjects":       {"requires subjects", func(s *scope) { s.Subjects = s.Subjects[:0] }},
		"kind":              {"scope kind is unsupported", func(s *scope) { s.Kind = "" }},
		"subject extension": {"subjects[0]: financial enrollment subject extension", func(s *scope) { s.Subjects[0].ExtensionID = "listus" }},
		"subject ID":        {"subjects[1]: subject.entityID is required", func(s *scope) { s.Subjects[1].EntityID = "" }},
		"order":             {"unique and canonically sorted", func(s *scope) { s.Subjects[0], s.Subjects[1] = s.Subjects[1], s.Subjects[0] }},
	})
}

func TestFinancialEnrollmentCanonicalSortsByExtensionThenEntity(t *testing.T) {
	scope := FinancialEnrollmentScope{Kind: FinancialEnrollmentScopeSubjects, Subjects: []FinancialEnrollmentSubjectRef{
		{ExtensionID: FinancialEnrollmentSubjectContactus, EntityID: "a"}, {ExtensionID: FinancialEnrollmentSubjectAssetus, EntityID: "z"},
	}}
	if got := scope.Canonical(); got.Subjects[0].EntityID != "z" || got.Validate() != nil {
		t.Fatalf("Canonical() = %+v, %v", got, got.Validate())
	}
	if scope.Subjects[0].EntityID != "a" {
		t.Fatal("Canonical() reordered its receiver")
	}
}

func TestFinancialOccurrenceQueryInvalidCases(t *testing.T) {
	type query = FinancialOccurrenceQuery
	runInvalidCases(t, func() query {
		return query{SpaceID: "spot~1", HappeningID: "h1", FromDate: "2026-09-01", ToDate: "2026-12-02", Timezone: "UTC"}
	}, query.ValidateForResolve, map[string]invalidCase[query]{
		"space length":       {"at most 30 UTF-8 bytes", func(q *query) { q.SpaceID = strings.Repeat("a", 31) }},
		"space character":    {"unsupported characters", func(q *query) { q.SpaceID = "bad/space" }},
		"space other prefix": {"unsupported characters", func(q *query) { q.SpaceID = "spam~1" }},
		"foreign happening":  {"same-Space bare Happening ID", func(q *query) { q.HappeningID = "h1@other" }},
		"unsafe happening":   {"not safe for a same-Space storage key", func(q *query) { q.HappeningID = "a/b" }},
		"control happening":  {"not safe for a same-Space storage key", func(q *query) { q.HappeningID = "a\nb" }},
		"from":               {"fromDate must be a real ISO date", func(q *query) { q.FromDate = "2026-02-30" }},
		"to before from":     {"toDate must be a real ISO date on or after", func(q *query) { q.ToDate = "2026-08-31" }},
		"window":             {"window exceeds 93 days", func(q *query) { q.ToDate = "2026-12-03" }},
		"timezone":           {"valid IANA location", func(q *query) { q.Timezone = "not/a-zone" }},
		"no happening":       {"happeningID is required to resolve", func(q *query) { q.HappeningID = "" }},
	})
}
