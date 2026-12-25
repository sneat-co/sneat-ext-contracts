package contract4competiostest

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/sneat-ext-contracts/competios/contract4competios"
)

var errBroken = errors.New("broken reply")

// brokenReply spoils what an otherwise correct implementation answers to one
// token. The suites give every probe its own token, so each case breaks one
// rule and the suite must report that rule and nothing else.
type brokenReply struct {
	token string
	nth   int // which call with the token to spoil; zero spoils all
	alter func(reply any, err *error)
	want  string
	// cascades marks a reply that later checks build on. Only the first
	// report must then name the rule.
	cascades bool
}

// refuse replaces the answer with an unexpected error.
func refuse(reply any, err *error) {
	reflect.ValueOf(reply).Elem().SetZero()
	*err = errBroken
}

// accept hides the error that the answer must have.
func accept(_ any, err *error) { *err = nil }

// misreport keeps refusing, but for the wrong reason.
func misreport(wrong error) func(any, *error) {
	return func(_ any, err *error) { *err = wrong }
}

func change[T any](mutate func(*T)) func(any, *error) {
	return func(reply any, _ *error) { mutate(reply.(*T)) }
}

// spoiler applies one brokenReply across all the fakes of a suite run.
type spoiler struct {
	brokenReply
	calls int
}

func (s *spoiler) spoil(token string, reply any, err *error) {
	if s.alter == nil || token != s.token {
		return
	}
	s.calls++
	if s.nth == 0 || s.nth == s.calls {
		s.alter(reply, err)
	}
}

func runBrokenReplies(t *testing.T, check func(*spoiler) []error, cases []brokenReply) {
	t.Helper()
	if violations := check(&spoiler{}); len(violations) != 0 {
		t.Fatalf("the unbroken fake was refused: %v", violations)
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			t.Parallel()
			violations := check(&spoiler{brokenReply: c})
			if len(violations) == 0 {
				t.Fatalf("nothing reported for a broken reply to %q", c.token)
			}
			if c.cascades {
				violations = violations[:1]
			}
			for _, violation := range violations {
				if !strings.Contains(violation.Error(), c.want) {
					t.Errorf("reported %q, want %q", violation, c.want)
				}
			}
		})
	}
}

// assertViolations asserts the exact list of violations by their texts.
func assertViolations(t *testing.T, violations []error, wants ...string) {
	t.Helper()
	if len(violations) != len(wants) {
		t.Fatalf("violations = %v, want %q", violations, wants)
	}
	for i, want := range wants {
		if !strings.Contains(violations[i].Error(), want) {
			t.Errorf("violation %d = %q, want %q", i, violations[i], want)
		}
	}
}

type spoiledProvider struct {
	contract4competios.ExecutionProvider
	*spoiler
}

func (p spoiledProvider) LaunchExecution(ctx context.Context, grant contract4competios.VerifiedOperationGrant, request contract4competios.ExecutionRequest) (contract4competios.ExecutionReceipt, error) {
	receipt, err := p.ExecutionProvider.LaunchExecution(ctx, grant, request)
	p.spoil(grant.Claims.TokenID, &receipt, &err)
	return receipt, err
}

func TestExecutionProviderSuiteNamesTheBrokenRule(t *testing.T) {
	t.Parallel()
	type receipt = contract4competios.ExecutionReceipt
	check := func(s *spoiler) []error {
		return CheckExecutionProvider(func() contract4competios.ExecutionProvider { return spoiledProvider{&referenceProvider{}, s} })
	}
	runBrokenReplies(t, check, []brokenReply{
		{token: "launch-token", nth: 1, alter: refuse, want: "first launch: broken reply"},
		{token: "launch-token", nth: 1, alter: change(func(r *receipt) { r.Status = contract4competios.ReceiptReplayed }), want: "first receipt = "},
		{token: "launch-token", nth: 2, alter: refuse, want: "same-token replay = "},
		{token: "launch-token", nth: 2, alter: change(func(r *receipt) { r.SafeReferences = []contract4competios.SafeReference{"safe:receipt:other"} }), want: "same-token replay = "},
		{token: "launch-token-fresh", alter: change(func(r *receipt) { r.SafeReferences = nil }), want: "fresh-token replay = "},
		{token: "populated-launch-bad-issuer", alter: accept, want: "populated launch issuer grant = "},
		{token: "populated-launch-bad-issuer", alter: change(func(r *receipt) { r.RequestID = "leak" }), want: "want empty receipt and ErrInvalidGrant"},
		{token: "populated-launch-retry-issuer", alter: refuse, want: "populated launch issuer valid retry = "},
		{token: "purpose-only-crossing", alter: accept, want: "populated launch purpose-only binder probe = "},
		{token: "populated-launch-binder-retry-purpose-only", alter: refuse, want: "populated launch purpose-only valid retry = "},
		{token: "mutation-baseline-game", alter: refuse, want: "game mutation baseline = "},
		{token: "changed-game", alter: accept, want: "game same-command mutation error = <nil>"},
		{token: "changed-provider", alter: misreport(contract4competios.ErrCommandConflict), want: "provider same-command mutation error = "},
		{token: "mutation-replay-game", alter: refuse, want: "game exact replay after rejection = "},
		{token: "independent-token", alter: refuse, want: "independent command = "},
		{token: "bad-issuer", alter: accept, want: "issuer grant was accepted"},
		{token: "valid-after-bad-issuer", alter: refuse, want: "valid launch after rejected issuer grant = "},
	})
}

func TestExecutionProviderSuiteChecksItsRequest(t *testing.T) {
	t.Parallel()
	check := func(request contract4competios.ExecutionRequest) []error {
		return CheckExecutionProviderWithRequest(func() contract4competios.ExecutionProvider { return &referenceProvider{} }, request)
	}
	changed := func(mutate func(*contract4competios.ExecutionRequestPayload)) contract4competios.ExecutionRequest {
		payload := executionFixture().Payload()
		mutate(&payload)
		return must(contract4competios.NewExecutionRequest(payload))
	}
	assertViolations(t, check(contract4competios.ExecutionRequest{}), "request fixture: ")
	assertViolations(t, check(executionFixtureFor("solo", "v1", nil, 1)), "request fixture needs at least two slots")
	assertViolations(t, check(changed(func(payload *contract4competios.ExecutionRequestPayload) {
		payload.Profile.ProviderExecuted.Deadline = time.Time{}
	})), "deadline mutation did not produce a valid request")
	// Three slots and no requested artifacts are ordinary requests.
	assertViolations(t, check(executionFixtureFor("three-slot-game", "v1", nil, 3)))
	assertViolations(t, check(changed(func(payload *contract4competios.ExecutionRequestPayload) { payload.RequestedPublicArtifacts = nil })))
}

func TestParticipantScheduledSuiteNamesTheBrokenRule(t *testing.T) {
	t.Parallel()
	request := gameBoardLiveScheduledFixture()
	policy := ParticipantScheduledProviderPolicy{
		ProviderID: request.ProviderID, AdapterID: request.AdapterID, GameID: request.GameID,
		RulesetVersion: request.RulesetVersion, SlotCount: 2,
	}
	check := func(s *spoiler) []error {
		return CheckParticipantScheduledProviderPolicy(func() contract4competios.ExecutionProvider {
			return spoiledProvider{&policyProvider{policy: policy}, s}
		}, request, policy)
	}
	runBrokenReplies(t, check, []brokenReply{
		{token: "policy-wrong game", alter: accept, want: "wrong game accepted by participant-scheduled provider"},
		{token: "policy-valid-after-wrong game", alter: refuse, want: "valid request after rejected wrong game = "},
		{token: "policy-wrong-purpose", alter: accept, want: "wrong grant purpose accepted by participant-scheduled provider"},
		{token: "policy-valid-after-purpose", alter: refuse, want: "valid request after rejected wrong grant purpose = "},
	})

	otherPolicy := policy
	otherPolicy.SlotCount = 3
	assertViolations(t, CheckParticipantScheduledProviderPolicy(nil, request, otherPolicy), "does not match declared provider boundary")
	stale := request
	stale.TypedPayloadDigest = payloadDigest("9")
	assertViolations(t, CheckParticipantScheduledProviderPolicy(nil, stale, policy), "request fixture: ")
}

type spoiledSink struct {
	contract4competios.ExecutionEventSink
	*spoiler
}

func (s spoiledSink) SubmitExecutionEvent(ctx context.Context, grant contract4competios.VerifiedOperationGrant, event contract4competios.ExecutionEvent) (contract4competios.EventAcknowledgement, error) {
	ack, err := s.ExecutionEventSink.SubmitExecutionEvent(ctx, grant, event)
	s.spoil(grant.Claims.TokenID, &ack, &err)
	return ack, err
}

func spoiledSinkFactory(s *spoiler) ExecutionEventSinkFactory {
	return func(request contract4competios.ExecutionRequest, receipt contract4competios.ExecutionReceipt) contract4competios.ExecutionEventSink {
		return spoiledSink{newReferenceEventSink(request, receipt), s}
	}
}

func TestEventSinkSuiteNamesTheBrokenRule(t *testing.T) {
	t.Parallel()
	check := func(s *spoiler) []error { return CheckExecutionEventSink(spoiledSinkFactory(s)) }
	runBrokenReplies(t, check, []brokenReply{
		{token: "premature-result-token", alter: accept, want: "result before start error = <nil>"},
		{token: "post-rejection-start-token", alter: refuse, want: "valid start after rejected premature result = "},
		{token: "post-rejection-result-token", alter: refuse, want: "valid result after rejected premature result = "},
		{token: "start-token", nth: 1, alter: refuse, want: "first start = "},
		{token: "start-token", nth: 2, alter: refuse, want: "same-token start replay = "},
		{token: "start-token-fresh", alter: refuse, want: "fresh-token start replay = "},
		{token: "started-populated-bad-issuer", alter: accept, want: "populated started issuer grant = "},
		{token: "started-populated-retry-issuer", alter: refuse, want: "populated started issuer valid retry = "},
		{token: "purpose-only-crossing", alter: accept, want: "purpose-only binder probe = "},
		{token: "terminal-binder-retry-purpose-only", alter: refuse, want: "populated terminal purpose-only valid retry = "},
		{token: "start-mutation-baseline-id", alter: refuse, want: "start id baseline = "},
		{token: "changed-start-id", alter: accept, want: "changed start id error = <nil>"},
		{token: "changed-start-contest", alter: misreport(contract4competios.ErrCommandConflict), want: "changed start contest error = "},
		{token: "start-mutation-replay-id", alter: refuse, want: "start id exact replay after rejection = "},
		{token: "start-mutation-result-id", alter: refuse, want: "start id journey after rejection = "},
		{token: "bad-event-issuer", alter: accept, want: "issuer event grant was accepted"},
		{token: "valid-after-bad-issuer", alter: refuse, want: "valid start after rejected issuer grant = "},
		{token: "result-token", alter: refuse, want: "first result = "},
		{token: "result-token-fresh", alter: refuse, want: "fresh-token result replay = "},
		{token: "result-mutation-start-id", alter: refuse, want: "result id start baseline = "},
		{token: "result-mutation-baseline-id", alter: refuse, want: "result id baseline = "},
		{token: "changed-result-placement rank", alter: accept, want: "changed result placement rank error = <nil>"},
		{token: "result-mutation-replay-id", alter: refuse, want: "result id exact replay after rejection = "},
		{token: "bound-start-unknown frozen entry", alter: refuse, want: "unknown frozen entry setup start: broken reply"},
		{token: "bound-token-unknown frozen entry", alter: accept, want: "unknown frozen entry was accepted"},
		{token: "valid-result-after-unknown frozen entry", alter: refuse, want: "valid result after rejected unknown frozen entry = "},
		{token: "late-token-failed", alter: accept, want: "post-terminal failed error = <nil>"},
		{token: "cancel-token", alter: refuse, want: "pre-start cancellation = "},
		{token: "after-cancel-token", alter: accept, want: "start after cancellation error = <nil>"},
		{token: "failure-token", alter: refuse, want: "pre-start failure = "},
	})
}

// A correct sink must pass for any contest its caller describes.
func TestEventSinkSuiteAcceptsAnyValidContest(t *testing.T) {
	t.Parallel()
	scheduled := gameBoardLiveScheduledFixture()
	three := executionFixtureFor("three-slot-game", "v1", nil, 3)
	for name, test := range map[string]struct {
		request contract4competios.ExecutionRequest
		ranks   []uint16
		mutate  func(*contract4competios.ExecutionResult)
	}{
		"another provider and a clear winner": {scheduled, []uint16{1, 2}, func(*contract4competios.ExecutionResult) {}},
		"the last slot won": {three, []uint16{1, 2, 3}, func(result *contract4competios.ExecutionResult) {
			result.Placements[0], result.Placements[2] = result.Placements[2], result.Placements[0]
			result.Placements[0].Rank, result.Placements[2].Rank = 1, 3
		}},
		"forfeited, replay still processing": {three, []uint16{1, 2, 2}, func(result *contract4competios.ExecutionResult) {
			result.Placements[0].Status = contract4competios.PlacementStatusForfeited
			result.Evidence.Replay = contract4competios.TerminalReplay{State: contract4competios.ReplayProcessing}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			receipt := executionReceiptFixture(test.request, "instance")
			result := resultFixtureForRequest(test.request, "instance", test.ranks).Payload()
			test.mutate(result.Result)
			assertViolations(t, CheckExecutionEventSinkWithEvents(spoiledSinkFactory(&spoiler{}), test.request, receipt, startEventFor(test.request), mustEvent(result)))
		})
	}
}

func startEventFor(request contract4competios.ExecutionRequest) contract4competios.ExecutionEvent {
	payload := startFixture("instance").Payload()
	payload.CompetitionID, payload.ContestID, payload.RequestID = request.CompetitionID, request.ContestID, request.ID
	payload.ProviderID, payload.AdapterID = request.ProviderID, request.AdapterID
	return mustEvent(payload)
}

func TestEventSinkSuiteChecksItsEvents(t *testing.T) {
	t.Parallel()
	request, start, result := executionFixture(), startFixture("instance"), resultFixture("instance")
	check := func(request contract4competios.ExecutionRequest, start, result contract4competios.ExecutionEvent) []error {
		return CheckExecutionEventSinkWithEvents(nil, request, executionReceiptFixture(request, "instance"), start, result)
	}
	assertViolations(t, check(request, startFixture("other"), resultFixture("other")), "start fixture is not request-bound", "result fixture is not request-bound")
	assertViolations(t, check(request, result, start), `start fixture is a "completed" event`, `result fixture is a "started" event`)
	solo := executionFixtureFor("solo", "v1", nil, 1)
	assertViolations(t, check(solo, start, resultFixtureForRequest(solo, "instance", []uint16{1})), "result fixture needs at least two slots")
}

type journeyEvents struct {
	started, terminal contract4competios.ExecutionEvent
}

type spoiledJourney struct {
	chessJourneyProvider
	*spoiler
}

func (p *spoiledJourney) LaunchExecution(ctx context.Context, grant contract4competios.VerifiedOperationGrant, request contract4competios.ExecutionRequest) (contract4competios.ExecutionReceipt, error) {
	return spoiledProvider{&p.chessJourneyProvider, p.spoiler}.LaunchExecution(ctx, grant, request)
}

func (p *spoiledJourney) LifecycleEvents(ctx context.Context, request contract4competios.ExecutionRequest, receipt contract4competios.ExecutionReceipt) (contract4competios.ExecutionEvent, contract4competios.ExecutionEvent, error) {
	var events journeyEvents
	var err error
	events.started, events.terminal, err = p.chessJourneyProvider.LifecycleEvents(ctx, request, receipt)
	p.spoil("lifecycle", &events, &err)
	return events.started, events.terminal, err
}

func TestJourneySuiteNamesTheBrokenRules(t *testing.T) {
	t.Parallel()
	changeEvent := func(event *contract4competios.ExecutionEvent, mutate func(*contract4competios.ExecutionEventPayload)) {
		payload := event.Payload()
		mutate(&payload)
		*event = mustEvent(payload)
	}
	for name, test := range map[string]struct {
		token string
		alter func(any, *error)
		wants []string
	}{
		"nothing": {},
		"launch":  {"journey-launch-token", refuse, []string{"journey launch: broken reply"}},
		"receipt": {"journey-launch-token", change(func(r *contract4competios.ExecutionReceipt) { r.CommandID = "other" }), []string{"journey receipt = "}},
		"events":  {"lifecycle", refuse, []string{"journey lifecycle: broken reply"}},
		"failed instead of completed": {"lifecycle", change(func(e *journeyEvents) {
			e.terminal = failureFixture(e.started, contract4competios.LifecycleEventFailed, "failure")
		}), []string{`journey event kinds = "started" -> "failed"`}},
		"cancelled before completion": {"lifecycle", change(func(e *journeyEvents) {
			e.started = failureFixture(e.started, contract4competios.LifecycleEventCancelled, "cancel")
		}), []string{`journey event kinds = "cancelled" -> "completed"`, "journey terminal acknowledgement = "}},
		"started twice": {"lifecycle", change(func(e *journeyEvents) { e.terminal = e.started }), []string{
			`journey event kinds = "started" -> "started"`, "journey terminal acknowledgement = {Status:replayed}",
		}},
		"started for another contest": {"lifecycle", change(func(e *journeyEvents) {
			changeEvent(&e.started, func(p *contract4competios.ExecutionEventPayload) { p.ContestID = "other" })
		}), []string{"journey start binding: ", "journey start acknowledgement = "}},
		"completed for another contest": {"lifecycle", change(func(e *journeyEvents) {
			changeEvent(&e.terminal, func(p *contract4competios.ExecutionEventPayload) { p.ContestID = "other" })
		}), []string{"journey terminal binding: ", "journey terminal acknowledgement = "}},
		"command used twice": {"lifecycle", change(func(e *journeyEvents) {
			changeEvent(&e.terminal, func(p *contract4competios.ExecutionEventPayload) { p.CommandID = e.started.CommandID })
		}), []string{contract4competios.ErrCommandConflict.Error()}},
		"a time JSON cannot carry": {"lifecycle", change(func(e *journeyEvents) {
			e.started.OccurredAt = time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)
		}), []string{"journey start binding: ", "started event privacy serialization: ", "journey start acknowledgement = "}},
		"rejection": {"journey-rejection-token", accept, []string{"journey provider accepted an invalid rejection probe"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &spoiler{brokenReply: brokenReply{token: test.token, alter: test.alter}}
			factory := func() ExecutionJourneyProvider { return &spoiledJourney{spoiler: s} }
			assertViolations(t, CheckExecutionJourney(factory, executionFixture(), nil), test.wants...)
		})
	}

	inspect := func(contract4competios.ExecutionEvent) error { return errBroken }
	violations := CheckExecutionJourney(func() ExecutionJourneyProvider { return &chessJourneyProvider{} }, executionFixture(), inspect)
	if len(violations) != 1 || violations[0] != errBroken {
		t.Errorf("violations = %v, want the inspection error", violations)
	}
}

type spoiledVerifier struct {
	contract4competios.OperationGrantVerifier
	*spoiler
	name string // the name of every call; the token when empty
}

func (v spoiledVerifier) VerifyOperationGrant(ctx context.Context, token contract4competios.EncodedAccessToken) (contract4competios.VerifiedOperationGrant, error) {
	grant, err := v.OperationGrantVerifier.VerifyOperationGrant(ctx, token)
	name := v.name
	if name == "" {
		name = string(token)
	}
	v.spoil(name, &grant, &err)
	return grant, err
}

func newReferenceVerifier(registry map[contract4competios.EncodedAccessToken]contract4competios.OperationGrant) *referenceVerifier {
	return &referenceVerifier{registry: registry, seen: map[string]contract4competios.OperationGrant{}}
}

func TestGrantVerifierSuiteNamesTheBrokenRule(t *testing.T) {
	t.Parallel()
	check := func(s *spoiler) []error {
		return CheckOperationGrantVerifier(func(registry map[contract4competios.EncodedAccessToken]contract4competios.OperationGrant) contract4competios.OperationGrantVerifier {
			return spoiledVerifier{newReferenceVerifier(registry), s, ""}
		})
	}
	runBrokenReplies(t, check, []brokenReply{
		{token: "opaque-good-a", alter: refuse, want: "good opaque token: broken reply"},
		{token: "opaque-good-b", alter: refuse, want: "second encoding for same exact jti: broken reply"},
		{token: `{"issuer":"forged"}`, alter: accept, want: "self-asserted raw claims bypassed opaque-token verification"},
		{token: "replayed-a", nth: 1, alter: refuse, want: "contest launch/adapter replay setup: broken reply"},
		{token: "replayed-b", nth: 1, alter: accept, want: "contest launch same token ID changed adapter error = <nil>"},
		{token: "opaque-fresh", alter: refuse, want: "fresh rotated-key token = "},
		{token: "bad-expired", alter: accept, want: "expired token was trusted"},
	})
}

type spoiledIssuer struct {
	contract4competios.OperationGrantIssuer
	*spoiler
}

func (i spoiledIssuer) IssueOperationGrant(ctx context.Context, request contract4competios.OperationGrantRequest) (contract4competios.IssuedOperationAccessToken, error) {
	issued, err := i.OperationGrantIssuer.IssueOperationGrant(ctx, request)
	i.spoil("issue", &issued, &err)
	return issued, err
}

func TestGrantAuthoritySuiteNamesTheBrokenRule(t *testing.T) {
	t.Parallel()
	check := func(s *spoiler) []error {
		return CheckOperationGrantAuthority(func(allowed contract4competios.OperationGrantRequest) (contract4competios.OperationGrantIssuer, contract4competios.OperationGrantVerifier) {
			registry := map[contract4competios.EncodedAccessToken]contract4competios.OperationGrant{}
			return spoiledIssuer{&referenceAuthority{registry: registry, allowed: allowed}, s}, spoiledVerifier{newReferenceVerifier(registry), s, "verify"}
		})
	}
	runBrokenReplies(t, check, []brokenReply{
		{token: "issue", nth: 1, alter: refuse, want: "contest launch issue valid operation token: broken reply"},
		{token: "issue", nth: 1, alter: change(func(issued *contract4competios.IssuedOperationAccessToken) { issued.TokenType = "other" }), want: "contest launch issued token metadata = "},
		{token: "verify", nth: 1, alter: refuse, want: "contest launch issued token verification/binding: broken reply"},
		{token: "verify", nth: 2, alter: refuse, want: "contest launch fresh rotated-key operation token = "},
		{token: "issue", nth: 3, alter: accept, want: "contest launch caller changed AdapterID"},
	})
}

// The suite can only prove that no caller fact defines policy if it changes
// every one of them.
func TestGrantAuthoritySuiteChangesEveryRequestField(t *testing.T) {
	mutations := operationGrantRequestMutations()
	request := operationGrantAuthorityScenarios()[0].operation
	fields := reflect.VisibleFields(reflect.TypeOf(request))
	if len(mutations) != len(fields) {
		t.Errorf("%d mutations for %d fields", len(mutations), len(fields))
	}
	for i, field := range fields {
		mutate, covered := mutations[field.Name]
		if !covered {
			t.Errorf("no mutation for %s", field.Name)
			continue
		}
		changed := request
		mutate(&changed)
		if reflect.ValueOf(changed).Field(i).Interface() == reflect.ValueOf(request).Field(i).Interface() {
			t.Errorf("the %s mutation leaves the field as it was", field.Name)
		}
	}
}

type spoiledSource struct {
	contract4competios.SourceArtifactProvider
	*spoiler
}

func (p spoiledSource) PlanManifestClosure(ctx context.Context, grant contract4competios.VerifiedOperationGrant, request contract4competios.ManifestClosurePlanRequest, manifestBytes []byte) (contract4competios.ClosurePlanReceipt, error) {
	receipt, err := p.SourceArtifactProvider.PlanManifestClosure(ctx, grant, request, manifestBytes)
	p.spoil(grant.Claims.TokenID, &receipt, &err)
	return receipt, err
}

func (p spoiledSource) ValidateAndRetainCandidate(ctx context.Context, grant contract4competios.VerifiedOperationGrant, request contract4competios.CandidateClosureRetentionRequest, transfer contract4competios.CandidateClosureTransfer) (contract4competios.ArtifactRetentionReceipt, error) {
	receipt, err := p.SourceArtifactProvider.ValidateAndRetainCandidate(ctx, grant, request, transfer)
	p.spoil(grant.Claims.TokenID, &receipt, &err)
	return receipt, err
}

func (p spoiledSource) VerifyArtifactDisclosure(ctx context.Context, grant contract4competios.VerifiedOperationGrant, request contract4competios.ArtifactDisclosureVerificationRequest, transfer contract4competios.CandidateClosureTransfer) (contract4competios.ArtifactDisclosureVerificationReceipt, error) {
	receipt, err := p.SourceArtifactProvider.VerifyArtifactDisclosure(ctx, grant, request, transfer)
	p.spoil(grant.Claims.TokenID, &receipt, &err)
	return receipt, err
}

func (p spoiledSource) PublishArtifact(ctx context.Context, grant contract4competios.VerifiedOperationGrant, request contract4competios.ArtifactPublicationRequest) (contract4competios.ArtifactPublicationReceipt, error) {
	receipt, err := p.SourceArtifactProvider.PublishArtifact(ctx, grant, request)
	p.spoil(grant.Claims.TokenID, &receipt, &err)
	return receipt, err
}

func TestSourceSuiteNamesTheBrokenRule(t *testing.T) {
	t.Parallel()
	type (
		planned   = contract4competios.ClosurePlanReceipt
		retained  = contract4competios.ArtifactRetentionReceipt
		disclosed = contract4competios.ArtifactDisclosureVerificationReceipt
		published = contract4competios.ArtifactPublicationReceipt
	)
	check := func(s *spoiler) []error {
		return CheckSourceArtifactProvider(func() contract4competios.SourceArtifactProvider {
			return spoiledSource{newReferenceSourceProvider(), s}
		})
	}
	cases := []brokenReply{
		{token: "manifest-kind-symlink", alter: accept, want: "symlink manifest entry was accepted"},
		{token: "manifest-token", alter: refuse, want: "manifest closure plan: broken reply"},
		{token: "manifest-token", alter: change(func(r *planned) { r.CommandID = "other" }), want: "closure plan receipt = "},
		{token: "manifest-token-fresh", alter: refuse, want: "closure plan replay = "},
		{token: "manifest-body-mismatch", alter: accept, want: "manifest digest/body mismatch was accepted"},
		{token: "manifest-command-conflict", alter: accept, want: "changed manifest command error = <nil>"},
		{token: "cross-stage-candidate-token", alter: accept, want: "manifest command reused for candidate error = <nil>"},
		{token: "candidate-token", alter: refuse, want: "candidate retention: broken reply"},
		{token: "candidate-token", alter: change(func(r *retained) { r.CommandID = "other" }), want: "retention receipt = ", cascades: true},
		{token: "candidate-token-fresh", alter: refuse, want: "candidate replay = "},
		{token: "candidate-body-mismatch", alter: accept, want: "candidate digest/body mismatch was accepted"},
		{token: "candidate-command-conflict", alter: accept, want: "changed candidate command error = <nil>"},
		{token: "wrong-path-token", alter: accept, want: "candidate path/plan mismatch was accepted"},
		{token: "symlink-token", alter: accept, want: "flattened symlink candidate was accepted"},
		{token: "wrong-plan-token", alter: accept, want: "unknown closure plan was accepted"},
		{token: "cross-stage-disclosure-token", alter: accept, want: "candidate command reused for disclosure error = <nil>"},
		{token: "wrong-disclosure-plan-id-token", alter: accept, want: "disclosure with wrong closure plan id was accepted"},
		{token: "valid-disclosure-after-wrong-plan-id", alter: refuse, want: "valid disclosure after wrong closure plan id = "},
		{token: "pre-disclosure-publication-token", alter: accept, want: "publication before matched disclosure was accepted"},
		{token: "mismatch-disclosure-token", alter: refuse, want: "mismatching disclosure = "},
		{token: "mismatch-publication-token", alter: accept, want: "publication after mismatched disclosure was accepted"},
		{token: "disclosure-token", alter: refuse, want: "matching disclosure = "},
		{token: "disclosure-token-fresh", alter: refuse, want: "disclosure replay = "},
		{token: "cross-stage-publication-token", alter: accept, want: "disclosure command reused for publication error = <nil>"},
		{token: "disclosure-command-conflict", alter: accept, want: "changed disclosure command error = <nil>"},
		{token: "publication-token", alter: change(func(r *published) { r.Status = contract4competios.ArtifactPublicationReplayed }), want: "publication receipt = "},
		{token: "publication-token-fresh", alter: refuse, want: "publication replay = "},
		{token: "publication-command-conflict", alter: accept, want: "changed publication command error = <nil>"},
		{token: "cross-stage-manifest-token", alter: accept, want: "publication command reused for manifest error = <nil>"},
		{token: "purpose-only-crossing", alter: accept, want: "purpose-only cross-purpose grant = "},

		{token: "ledger-setup-manifest-token", alter: refuse, want: "setup: manifest prerequisite: broken reply"},
		{token: "ledger-setup-manifest-token", alter: change(func(r *planned) { r.CommandID = "other" }), want: "setup: manifest prerequisite: " + contract4competios.ErrInvalidExecution.Error()},
		{token: "ledger-setup-candidate-token", alter: change(func(r *retained) { r.CommandID = "other" }), want: "setup: retention prerequisite: " + contract4competios.ErrInvalidExecution.Error()},
		{token: "ledger-setup-disclosure-token", alter: change(func(r *disclosed) { r.CommandID = "other" }), want: "setup: disclosure prerequisite: " + contract4competios.ErrInvalidExecution.Error()},
		{token: "ledger-setup-disclosure-token", alter: change(func(r *disclosed) { r.Verdict = contract4competios.ArtifactDisclosureMismatched }), want: `setup: disclosure prerequisite: verdict "mismatched" for the retained files`},
		{token: "ledger-manifest-token", nth: 1, alter: refuse, want: "source command ledger first " + string(contract4competios.GrantPurposeManifestClosurePlan) + ": broken reply"},
		{token: "ledger-manifest-token", nth: 1, alter: change(func(r *planned) { *r = planned{} }), want: "source command ledger first " + string(contract4competios.GrantPurposeManifestClosurePlan) + ": " + contract4competios.ErrInvalidExecution.Error()},
		{token: "ledger-publication-token", alter: accept, want: " -> " + string(contract4competios.GrantPurposeArtifactPublish) + " error = <nil>"},
	}
	for _, stage := range []string{"manifest", "candidate", "disclosure", "publication"} {
		cases = append(cases,
			brokenReply{token: "populated-" + stage + "-bad-issuer", alter: accept, want: "populated " + stage + " issuer grant = "},
			brokenReply{token: "populated-" + stage + "-retry-issuer", alter: refuse, want: "populated " + stage + " issuer valid retry = "},
			brokenReply{token: "populated-" + stage + "-purpose-only-retry", alter: refuse, want: "populated " + stage + " valid retry after purpose-only cross-purpose grant = "},
		)
	}
	runBrokenReplies(t, check, cases)
}

// Every crossing must be refused by the operation it is aimed at, or the
// suites would demand a rejection the contract does not make.
func TestCrossPurposeProbesAreInvalidForTheirTarget(t *testing.T) {
	request := executionFixture()
	for _, probe := range launchBinderReplayProbes(request) {
		if err := contract4competios.ValidateLaunchGrantForRequest(probe.grant, launchRouteFixture(request), request); !errors.Is(err, contract4competios.ErrInvalidGrant) {
			t.Errorf("launch %s error = %v, want ErrInvalidGrant", probe.name, err)
		}
	}
	for _, event := range []contract4competios.ExecutionEvent{startFixture("instance"), resultFixture("instance")} {
		for _, probe := range eventBinderReplayProbes(event) {
			if err := contract4competios.ValidateEventGrantForEvent(probe.grant, eventRouteFixture(event), event); !errors.Is(err, contract4competios.ErrInvalidGrant) {
				t.Errorf("%s %s error = %v, want ErrInvalidGrant", event.Kind, probe.name, err)
			}
		}
	}
}

func TestFixturesPanicOnImpossibleInput(t *testing.T) {
	launch := launchGrantFixture(executionFixture(), "token", "key-a").Claims
	for want, build := range map[string]func(){
		"broken reply":                         func() { must(0, errBroken) },
		"unsupported execution profile":        func() { resultFixtureForRequest(contract4competios.ExecutionRequest{}, "instance", nil) },
		"rank count does not match slots":      func() { resultFixtureForRequest(executionFixture(), "instance", []uint16{1}) },
		"invalid cross-purpose replay fixture": func() { crossPurposeReplayProbes(launch, launch) },
	} {
		t.Run(want, func(t *testing.T) {
			defer func() {
				got := recover()
				if err, ok := got.(error); ok {
					got = err.Error()
				}
				if got != want {
					t.Errorf("panic = %v, want %q", got, want)
				}
			}()
			build()
		})
	}
}

func TestInOrderYieldsByNameAndStops(t *testing.T) {
	var got []string
	for name, value := range inOrder(map[string]string{"c": "3", "a": "1", "b": "2"}) {
		got = append(got, name+value)
		if name == "b" {
			break
		}
	}
	if !reflect.DeepEqual(got, []string{"a1", "b2"}) {
		t.Errorf("got %v", got)
	}
}
