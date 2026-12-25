package contract4competios

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"
)

// invalidCase changes one thing in a valid value.
type invalidCase[T any] struct {
	name   string
	mutate func(*T)
}

// runInvalidCases asserts that valid() passes validate and that every case,
// applied to a fresh valid value, is refused with want.
func runInvalidCases[T any](t *testing.T, valid func() T, validate func(T) error, want error, cases []invalidCase[T]) {
	t.Helper()
	if err := validate(valid()); err != nil {
		t.Fatalf("the valid value was refused: %v", err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			value := valid()
			c.mutate(&value)
			if err := validate(value); !errors.Is(err, want) {
				t.Fatalf("error = %v, want %v", err, want)
			}
		})
	}
}

// assertEveryFieldRequired asserts that valid passes validate and that
// clearing any one of its fields, except the optional ones, is refused with
// want.
func assertEveryFieldRequired[T any](t *testing.T, valid T, validate func(T) error, want error, optional ...string) {
	t.Helper()
	var cases []invalidCase[T]
	for i, field := range reflect.VisibleFields(reflect.TypeFor[T]()) {
		if !slices.Contains(optional, field.Name) {
			cases = append(cases, invalidCase[T]{"without " + field.Name, func(value *T) {
				reflect.ValueOf(value).Elem().Field(i).SetZero()
			}})
		}
	}
	runInvalidCases(t, func() T { return valid }, validate, want, cases)
}

// built adapts a constructor, which digests its payload again, so that a
// changed payload is refused for its content and not for a stale digest.
func built[P, R any](build func(P) (R, error)) func(P) error {
	return func(payload P) error {
		_, err := build(payload)
		return err
	}
}

func TestConstructorsRequireEveryPayloadField(t *testing.T) {
	t.Run("execution request", func(t *testing.T) {
		assertEveryFieldRequired(t, providerRequestPayloadFixture(), built(NewExecutionRequest), ErrInvalidExecution, "RequestedPublicArtifacts")
	})
	t.Run("execution event", func(t *testing.T) {
		assertEveryFieldRequired(t, completedEventPayloadFixture(), built(NewExecutionEvent), ErrInvalidExecution, "Failure")
	})
	t.Run("manifest closure plan request", func(t *testing.T) {
		assertEveryFieldRequired(t, manifestRequestFixture(t).Payload(), built(NewManifestClosurePlanRequest), ErrInvalidGrant)
	})
	t.Run("closure plan", func(t *testing.T) {
		assertEveryFieldRequired(t, closurePlanFixture(t).Payload(), built(NewClosurePlan), ErrInvalidExecution)
	})
	t.Run("candidate retention request", func(t *testing.T) {
		assertEveryFieldRequired(t, candidateRequestFixture(t).Payload(), built(NewCandidateClosureRetentionRequest), ErrInvalidGrant)
	})
	t.Run("publication request", func(t *testing.T) {
		assertEveryFieldRequired(t, publicationRequestFixture(t).Payload(), built(NewArtifactPublicationRequest), ErrInvalidGrant)
	})
	t.Run("disclosure request", func(t *testing.T) {
		assertEveryFieldRequired(t, disclosureRequestFixture(t).Payload(), built(NewArtifactDisclosureVerificationRequest), ErrInvalidGrant)
	})
}

// JSON cannot carry a year past 9999, so such a time cannot be digested.
func TestConstructorsReportATimeThatCannotBeDigested(t *testing.T) {
	tooLate := time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)
	request := scheduledRequestPayloadFixture()
	request.Profile.ParticipantScheduled.StartsAt = tooLate
	event := completedEventPayloadFixture()
	event.OccurredAt = tooLate
	_, requestErr := NewExecutionRequest(request)
	_, eventErr := NewExecutionEvent(event)
	for name, err := range map[string]error{"request": requestErr, "event": eventErr} {
		if err == nil || errors.Is(err, ErrInvalidExecution) {
			t.Errorf("%s error = %v, want the encoding error", name, err)
		}
	}
}

func TestReceiptsMustMatchEveryFactOfTheirRequest(t *testing.T) {
	t.Run("execution", func(t *testing.T) {
		request := mustExecutionRequest(t, providerRequestPayloadFixture())
		validate := func(receipt ExecutionReceipt) error { return ValidateExecutionReceiptForRequest(receipt, request) }
		assertEveryFieldRequired(t, executionReceiptFor(request), validate, ErrInvalidExecution, "SafeReferences")
	})
	t.Run("closure plan", func(t *testing.T) {
		request, plan := manifestRequestFixture(t), closurePlanFixture(t)
		validate := func(receipt ClosurePlanReceipt) error {
			return ValidateClosurePlanReceiptForRequest(receipt, request)
		}
		receipt := ClosurePlanReceipt{
			ProviderID: request.ProviderID, AdapterID: request.AdapterID, CommandID: request.CommandID,
			ParticipantID: request.ParticipantID, ParticipantVersionID: request.ParticipantVersionID,
			RequestPayloadDigest: request.TypedPayloadDigest, Plan: plan, Status: ClosurePlanReceiptAccepted,
		}
		assertEveryFieldRequired(t, receipt, validate, ErrInvalidExecution)
	})
	t.Run("retention", func(t *testing.T) {
		request := candidateRequestFixture(t)
		validate := func(receipt ArtifactRetentionReceipt) error {
			return ValidateArtifactRetentionReceiptForRequest(receipt, request)
		}
		receipt := ArtifactRetentionReceipt{
			ReceiptID: "retention-1", ProviderID: request.ProviderID, AdapterID: request.AdapterID, CommandID: request.CommandID,
			ParticipantID: request.ParticipantID, ParticipantVersionID: request.ParticipantVersionID,
			ClosurePlanID: request.ClosurePlanID, ClosurePlanDigest: request.ClosurePlanDigest,
			CandidateRequestDigest: request.TypedPayloadDigest, ArtifactDigest: testArtifactDigest("9"), Status: ArtifactRetentionAccepted,
		}
		assertEveryFieldRequired(t, receipt, validate, ErrInvalidExecution)
		assertEveryFieldRequired(t, receipt, validateArtifactRetentionReceipt, ErrInvalidExecution)
	})
}

func executionReceiptFor(request ExecutionRequest) ExecutionReceipt {
	return ExecutionReceipt{
		RequestID: request.ID, CommandID: request.CommandID, ProviderID: request.ProviderID, AdapterID: request.AdapterID,
		ProviderInstanceID: "instance-1", Status: ReceiptAccepted,
	}
}

func TestExecutionEventRejectsAPayloadOfAnotherKind(t *testing.T) {
	runInvalidCases(t, completedEventPayloadFixture, built(NewExecutionEvent), ErrInvalidExecution, []invalidCase[ExecutionEventPayload]{
		{"started with a result", func(e *ExecutionEventPayload) { e.Kind = LifecycleEventStarted }},
		{"unknown kind", func(e *ExecutionEventPayload) { e.Kind = "paused" }},
		{"unknown placement status", func(e *ExecutionEventPayload) { e.Result.Placements[0].Status = "abandoned" }},
	})
}

// boundExecution is a completed event with what it must be bound to.
type boundExecution struct {
	event   ExecutionEventPayload
	request ExecutionRequest
	receipt ExecutionReceipt
}

func (b boundExecution) validate(t *testing.T) error {
	t.Helper()
	return ValidateExecutionEventForExecution(mustExecutionEvent(t, b.event), b.request, b.receipt)
}

func TestCompletedEventMustBelongToItsExecution(t *testing.T) {
	scheduledRequest := mustExecutionRequest(t, scheduledRequestPayloadFixture())
	scheduledResult := participantScheduledCompletedEvent(t, scheduledRequest).Result
	valid := func() boundExecution {
		request := mustExecutionRequest(t, providerRequestPayloadFixture())
		event := completedEventPayloadFixture()
		event.Result.Placements = event.Result.Placements[:2]
		provenance := event.Result.Evidence.ProviderExecuted
		provenance.ParticipantArtifactDigests = provenance.ParticipantArtifactDigests[:2]
		provenance.ProviderConfigurationDigest = DigestProviderConfiguration(request.Profile.ProviderExecuted.Configuration)
		return boundExecution{event, request, executionReceiptFor(request)}
	}
	validate := func(b boundExecution) error { return b.validate(t) }
	runInvalidCases(t, valid, validate, ErrInvalidExecution, []invalidCase[boundExecution]{
		{"another contest", func(b *boundExecution) { b.event.ContestID = "contest-2" }},
		{"another instance", func(b *boundExecution) { b.receipt.ProviderInstanceID = "instance-2" }},
		{"fewer placements than slots", func(b *boundExecution) {
			b.event.Result.Placements = b.event.Result.Placements[:1]
			provenance := b.event.Result.Evidence.ProviderExecuted
			provenance.ParticipantArtifactDigests = provenance.ParticipantArtifactDigests[:1]
		}},
		{"another entry", func(b *boundExecution) { b.event.Result.Placements[1].EntryID = "entry-x" }},
		{"another configuration", func(b *boundExecution) {
			b.event.Result.Evidence.ProviderExecuted.ProviderConfigurationDigest = testArtifactDigest("4")
		}},
		{"another artifact", func(b *boundExecution) {
			b.event.Result.Evidence.ProviderExecuted.ParticipantArtifactDigests[1] = testArtifactDigest("4")
		}},
		{"evidence of another profile", func(b *boundExecution) { b.event.Result.Evidence = scheduledResult.Evidence }},
	})

	t.Run("scheduled contest with provider evidence", func(t *testing.T) {
		b := valid()
		b.request, b.receipt = scheduledRequest, executionReceiptFor(scheduledRequest)
		b.event.Result.Placements = scheduledResult.Placements
		if err := b.validate(t); !errors.Is(err, ErrInvalidExecution) {
			t.Fatalf("error = %v, want ErrInvalidExecution", err)
		}
		b.event.Result.Evidence = scheduledResult.Evidence
		if err := b.validate(t); err != nil {
			t.Fatalf("its own evidence was refused: %v", err)
		}
	})
}

func TestTransferMustHoldEveryPlannedFile(t *testing.T) {
	validate := func(transfer CandidateClosureTransfer) error {
		return ValidateArtifactDisclosureInput(disclosureRequestFixture(t), closurePlanFixture(t), transfer)
	}
	runInvalidCases(t, candidateTransferFixture, validate, ErrInvalidGrant, []invalidCase[CandidateClosureTransfer]{
		{"missing file", func(transfer *CandidateClosureTransfer) { transfer.Files = transfer.Files[:1] }},
		{"changed bytes", func(transfer *CandidateClosureTransfer) { transfer.Files[0].Bytes = []byte("other") }},
	})
	otherPlan := disclosureRequestFixture(t)
	otherPlan.ClosurePlanID = "plan-2"
	if err := ValidateArtifactDisclosureInput(otherPlan, closurePlanFixture(t), candidateTransferFixture()); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("another plan error = %v, want ErrInvalidGrant", err)
	}
}

func TestOperationGrantsAreExact(t *testing.T) {
	request, grant, route := launchGrantFixture(t)
	if got := GrantScopeForPurpose("contest.pause"); got != "" {
		t.Errorf("scope of an unknown purpose = %q, want none", got)
	}
	clone := func() OperationGrant { return grant }
	t.Run("verified", func(t *testing.T) {
		validate := func(actual OperationGrant) error { return ValidateExactOperationGrant(actual, grant) }
		runInvalidCases(t, clone, validate, ErrInvalidGrant, []invalidCase[OperationGrant]{
			{"another token", func(g *OperationGrant) { g.TokenID = "token-2" }},
			{"later expiry", func(g *OperationGrant) { g.ExpiresAt = g.ExpiresAt.Add(time.Second) }},
		})
	})
	t.Run("issued", func(t *testing.T) {
		validate := func(issued OperationGrant) error {
			return ValidateIssuedOperationGrantForRequest(issued, grant.RequestedOperation())
		}
		runInvalidCases(t, clone, validate, ErrInvalidGrant, []invalidCase[OperationGrant]{
			{"another command", func(g *OperationGrant) { g.CommandID = "command-2" }},
		})
	})
	t.Run("well-formed", func(t *testing.T) {
		runInvalidCases(t, clone, ValidateOperationGrant, ErrInvalidGrant, []invalidCase[OperationGrant]{
			{"unknown purpose", func(g *OperationGrant) { g.Purpose = "contest.pause" }},
			{"scope of another purpose", func(g *OperationGrant) { g.Scope = GrantScopeContestStarted }},
			{"start without an instance", func(g *OperationGrant) {
				g.Purpose, g.Scope = GrantPurposeContestStarted, GrantScopeContestStarted
			}},
		})
	})
	t.Run("route", func(t *testing.T) {
		validate := func(route OperationRouteBinding) error {
			return ValidateLaunchGrantForRequest(VerifiedOperationGrant{Claims: grant}, route, request)
		}
		assertEveryFieldRequired(t, route, validate, ErrInvalidGrant)
	})
}

func TestTransportShapeRejectsControlCharacters(t *testing.T) {
	runInvalidCases(t, validExecutionLaunchEnvelope, ValidateExecutionLaunchEnvelope, ErrInvalidGrant, []invalidCase[ExecutionLaunchEnvelope]{
		{"tab in the resource", func(e *ExecutionLaunchEnvelope) { e.Resource += "\t" }},
		{"delete in the content type", func(e *ExecutionLaunchEnvelope) { e.ContentType = "text\x7fplain" }},
	})
}

func TestFormatStagesRejectImpossibleShapes(t *testing.T) {
	valid := func() []FormatStageCapability {
		stages, _ := FixedKnockoutStages(2)
		stages = slices.Clone(stages)
		stages[0].QualificationDestinations = slices.Clone(stages[0].QualificationDestinations)
		return stages
	}
	runInvalidCases(t, valid, ValidateFormatStages, ErrInvalidFormatCapability, []invalidCase[[]FormatStageCapability]{
		{"stage without an ID", func(s *[]FormatStageCapability) { (*s)[0].StageID = "" }},
		{"more advance than take part", func(s *[]FormatStageCapability) {
			(*s)[1].AdvancementCountPerContest = (*s)[1].ParticipantCountPerContest + 1
		}},
		{"slot past the target contest", func(s *[]FormatStageCapability) {
			(*s)[0].QualificationDestinations[0].TargetSlot = (*s)[1].ParticipantCountPerContest
		}},
		{"one qualifier sent twice", func(s *[]FormatStageCapability) {
			destinations := (*s)[0].QualificationDestinations
			destinations[1].SourceContest, destinations[1].QualifierIndex = destinations[0].SourceContest, destinations[0].QualifierIndex
		}},
	})
}

func TestEventRegistrationValuesRequireEveryField(t *testing.T) {
	identity := TournamentIdentity{EventID: "event-1", TournamentID: "tournament-1", CompetitionID: "competition-1"}
	t.Run("price", func(t *testing.T) {
		assertEveryFieldRequired(t, validParticipationPrice(), ValidateTournamentParticipationPrice, ErrInvalidEventRegistration, "AmountMinor")
	})
	t.Run("tournament", func(t *testing.T) {
		assertEveryFieldRequired(t, identity, ValidateTournamentIdentity, ErrInvalidEventRegistration)
	})
	t.Run("entry validation request", func(t *testing.T) {
		assertEveryFieldRequired(t, BookOnlineEntryValidationRequest{
			RequestID: "request-1", Tournament: identity, ProposedEntryID: "entry-1",
			ParticipantKind: ParticipantTeam, ParticipantID: "team-1", ApplicantAccountID: "captain-1",
		}, ValidateBookOnlineEntryValidationRequest, ErrInvalidEventRegistration, "InviteProof")
	})
	t.Run("entry validation", func(t *testing.T) {
		valid := BookOnlineEntryValidation{
			RequestID: "request-1", Tournament: identity, TournamentVersion: 3, TargetVersion: 2,
			ProposedEntryID: "entry-1", ParticipantKind: ParticipantIndividual, ParticipantID: "player-1",
			EnrolmentPolicy: EnrolmentOpen, Capacity: 16, FulfilmentMode: RegistrationFulfilmentBookOnline,
			Price: validParticipationPrice(), Payer: EntryPayerAuthority{AccountID: "parent-1", Role: EntryPayerGuardian},
		}
		assertEveryFieldRequired(t, valid, ValidateBookOnlineEntryValidation, ErrInvalidEventRegistration, "RegistrationLockAt")
		runInvalidCases(t, func() BookOnlineEntryValidation { return valid }, ValidateBookOnlineEntryValidation, ErrInvalidEventRegistration, []invalidCase[BookOnlineEntryValidation]{
			{"zero registration lock", func(v *BookOnlineEntryValidation) { v.RegistrationLockAt = new(time.Time) }},
			{"individual paid by a captain", func(v *BookOnlineEntryValidation) { v.Payer.Role = EntryPayerCaptain }},
		})
	})
	t.Run("cancellation validation", func(t *testing.T) {
		valid := BookOnlineEntryCancellationValidation{
			RequestID: "cancel-1", BookingReference: "bookius:booking-1", TargetVersion: 2, BookingRevision: 4,
			Tournament: identity, EntryID: "entry-1", Origin: BookOnlineCancellationParticipant,
			Authorized: true, RefundAuthorized: true, CurrentTournamentVersion: 9,
			AuthorityEvidence: "competios-proof-1", ValidatedAt: contractTestTime,
		}
		// An unlocked participant is always refunded.
		assertEveryFieldRequired(t, valid, ValidateBookOnlineEntryCancellationValidation, ErrInvalidEventRegistration, "RegistrationLocked", "AuthoriserAccountID")
	})
	t.Run("attendance", func(t *testing.T) {
		assertEveryFieldRequired(t, AttendanceProjection{EventReference: "eventius:event-1", Status: "accepted"},
			ValidateAttendanceProjection, ErrInvalidEventRegistration, "InvitationReference")
	})
}

func TestConfirmationEvidenceMustMatchThePrice(t *testing.T) {
	valid := BookOnlineEntryConfirmation{
		AttemptID: "attempt-1", BookingReference: "bookius:booking-1", TargetVersion: 2, BookingRevision: 4,
		Tournament:      TournamentIdentity{EventID: "event-1", TournamentID: "tournament-1", CompetitionID: "competition-1"},
		ProposedEntryID: "entry-1", ParticipantKind: ParticipantPair, Payer: EntryPayerAuthority{AccountID: "captain-1", Role: EntryPayerCaptain},
		Price: validParticipationPrice(), Evidence: ParticipationConfirmationEvidence{Kind: ParticipationConfirmationFree}, ConfirmedAt: contractTestTime,
	}
	assertEveryFieldRequired(t, valid, ValidateBookOnlineEntryConfirmation, ErrInvalidEventRegistration)
	runInvalidCases(t, func() BookOnlineEntryConfirmation { return valid }, ValidateBookOnlineEntryConfirmation, ErrInvalidEventRegistration, []invalidCase[BookOnlineEntryConfirmation]{
		{"free entry with a settlement reference", func(v *BookOnlineEntryConfirmation) { v.Evidence.Reference = "stripe:checkout-1" }},
		{"paid entry with free evidence", func(v *BookOnlineEntryConfirmation) { v.Price.AmountMinor = 2500 }},
	})
}

func TestPaidParticipationAttemptHoldsExpire(t *testing.T) {
	expires := contractTestTime.Add(time.Hour)
	valid := PaidParticipationAttempt{
		AttemptID: "attempt-1", RegistrationCommandID: "register-1", BookingReference: "bookius:booking-1",
		Tournament: TournamentIdentity{EventID: "event-1", TournamentID: "tournament-1", CompetitionID: "competition-1"},
		Price:      validParticipationPrice(), State: ParticipationPaymentHeld, ExpiresAt: &expires,
	}
	assertEveryFieldRequired(t, valid, ValidatePaidParticipationAttempt, ErrInvalidEventRegistration)
	runInvalidCases(t, func() PaidParticipationAttempt { return valid }, ValidatePaidParticipationAttempt, ErrInvalidEventRegistration, []invalidCase[PaidParticipationAttempt]{
		{"unknown state", func(v *PaidParticipationAttempt) { v.State = "disputed" }},
		{"awaiting checkout without an end", func(v *PaidParticipationAttempt) {
			v.State, v.ExpiresAt = ParticipationPaymentAwaitingCheckout, new(time.Time)
		}},
	})
	for _, state := range []ParticipationPaymentState{ParticipationPaymentPaid, ParticipationPaymentFailed, ParticipationPaymentExpired, ParticipationPaymentRefunded} {
		settled := valid
		settled.State, settled.ExpiresAt = state, nil
		if err := ValidatePaidParticipationAttempt(settled); err != nil {
			t.Errorf("%s attempt without an expiry was refused: %v", state, err)
		}
	}
}
