import { describe, expect, expectTypeOf, it } from 'vitest';
import {
  COMMITTEDME_ASYNC_ACTION_NAMES,
  isCommittedMeAsyncActionName,
  isCommittedMeAsyncEnvelope,
  type CommittedMeAsyncActionName,
  type CommittedMeAsyncStatus,
  type CommittedMePostAssignStatus,
  type IAsyncActionStatusRequest,
  type IAsyncActionStatusResponse,
  type ICommittedMeAsyncEnvelope,
  type IPersonalSubscriptionSetupCardCheckout,
  type IPersonalSubscriptionSetupRequest,
  type IPersonalSubscriptionSetupResponse,
} from './index';

const confirming = {
  status: 'confirming', attemptID: 'attempt-1', targetID: 'target-1',
} as const satisfies ICommittedMeAsyncEnvelope;

describe('async action names', () => {
  it('lists exactly the six gated HTTP actions', () => {
    expect(COMMITTEDME_ASYNC_ACTION_NAMES).toEqual([
      'goal_book', 'session_reschedule', 'personal_subscribe',
      'admin_group_assign', 'substitution_accept', 'admin_approval_decide',
    ]);
    expectTypeOf<CommittedMeAsyncActionName>().toEqualTypeOf<
      | 'goal_book' | 'session_reschedule' | 'personal_subscribe'
      | 'admin_group_assign' | 'substitution_accept' | 'admin_approval_decide'
    >();
  });

  it.each(COMMITTEDME_ASYNC_ACTION_NAMES)('accepts %s', (name) => {
    expect(isCommittedMeAsyncActionName(name)).toBe(true);
  });

  it.each([
    // Engine action names.
    'member_goal_book', 'goal_oneoff_reschedule', 'cm_nonres_slot_intent', 'goal_substitution_commit',
    // HTTP actions that never answer asynchronously.
    'session_mentor_cancel', 'goal_oneoff_order', 'async_action_status', 'personal_subscription_setup',
    '', 'GOAL_BOOK', ' goal_book', 'toString', 'length',
  ])('refuses %j', (name) => {
    expect(isCommittedMeAsyncActionName(name)).toBe(false);
  });

  it('narrows a string', () => {
    const names: string[] = ['member_goal_book', 'goal_book'];
    const gated = names.filter(isCommittedMeAsyncActionName);
    expectTypeOf(gated).toEqualTypeOf<CommittedMeAsyncActionName[]>();
    expect(gated).toEqual(['goal_book']);
  });
});

describe('async envelope', () => {
  it.each<[string, ICommittedMeAsyncEnvelope]>([
    ['confirming', confirming],
    ['confirmed', { ...confirming, status: 'confirmed', subscriptionID: 'sub-1' }],
    ['failed', { ...confirming, status: 'failed', errorCode: 'conflict', message: 'The slot is taken.' }],
    ['assigned, launch check pending', { ...confirming, status: 'confirmed', postAssign: 'pending' }],
    ['assigned, launch check done', {
      ...confirming, status: 'confirmed', postAssign: 'done', approvalID: 'approval-1', approvalState: 'pending',
    }],
  ])('accepts a %s envelope after a JSON round trip', (_name, envelope) => {
    const body: unknown = JSON.parse(JSON.stringify(envelope));
    expect(isCommittedMeAsyncEnvelope(body)).toBe(true);
    expect(body).toEqual(envelope);
  });

  it('accepts fields added by a newer server', () => {
    expect(isCommittedMeAsyncEnvelope({ ...confirming, scheduleID: 'schedule-1' })).toBe(true);
  });

  it.each<[string, unknown]>([
    ['undefined', undefined],
    ['null', null],
    ['a string', 'confirming'],
    ['an array', [confirming]],
    ['an empty object', {}],
    ['a synchronous subscribe response', { subscription: { id: 'sub-1' }, setup: { sessionID: 's', url: 'u' } }],
    ['an error body', { error: { code: 'needs_approval' } }],
    ['an unknown status', { ...confirming, status: 'pending' }],
    ['a missing attemptID', { status: 'confirming', targetID: 'target-1' }],
    ['a missing targetID', { status: 'confirming', attemptID: 'attempt-1' }],
    ['an unknown postAssign', { ...confirming, postAssign: 'failed' }],
    ['a null postAssign', { ...confirming, postAssign: null }],
  ])('refuses %s', (_name, value) => {
    expect(isCommittedMeAsyncEnvelope(value)).toBe(false);
  });

  it.each(['subscriptionID', 'approvalID', 'approvalState', 'errorCode', 'message'])(
    'refuses a non-string %s', (field) => {
      expect(isCommittedMeAsyncEnvelope({ ...confirming, [field]: 1 })).toBe(false);
      expect(isCommittedMeAsyncEnvelope({ ...confirming, [field]: null })).toBe(false);
    },
  );

  it('fixes the wire shape', () => {
    expectTypeOf<CommittedMeAsyncStatus>().toEqualTypeOf<'confirming' | 'confirmed' | 'failed'>();
    expectTypeOf<CommittedMePostAssignStatus>().toEqualTypeOf<'pending' | 'done'>();
    expectTypeOf<ICommittedMeAsyncEnvelope>().toEqualTypeOf<{
      readonly status: CommittedMeAsyncStatus;
      readonly attemptID: string;
      readonly targetID: string;
      readonly subscriptionID?: string;
      readonly approvalID?: string;
      readonly approvalState?: string;
      readonly postAssign?: CommittedMePostAssignStatus;
      readonly errorCode?: string;
      readonly message?: string;
    }>();
    expectTypeOf<IAsyncActionStatusResponse>().toEqualTypeOf<ICommittedMeAsyncEnvelope>();
  });
});

describe('async_action_status request', () => {
  it('takes a gated HTTP action and the original requestID', () => {
    expectTypeOf<{ action: 'goal_book'; requestID: string }>().toExtend<IAsyncActionStatusRequest>();
    expectTypeOf<{ action: 'goal_book'; requestID: string; userID: string }>().toExtend<IAsyncActionStatusRequest>();
    expectTypeOf<{ action: 'member_goal_book'; requestID: string }>().not.toExtend<IAsyncActionStatusRequest>();
    expectTypeOf<{ action: 'goal_book' }>().not.toExtend<IAsyncActionStatusRequest>();
  });
});

describe('personal_subscription_setup', () => {
  interface HostSubscription { id: string; state: 'active' | 'pending' }
  interface HostCheckout { sessionID: string; url: string; mode: 'test' | 'live' }

  it('requires only the subscriptionID', () => {
    expectTypeOf<{ subscriptionID: string }>().toExtend<IPersonalSubscriptionSetupRequest>();
    expectTypeOf<{ subscriptionID: string; requestID: string }>().toExtend<IPersonalSubscriptionSetupRequest>();
    expectTypeOf<{ requestID: string }>().not.toExtend<IPersonalSubscriptionSetupRequest>();
  });

  it('binds host DTOs without duplicating them', () => {
    type Bound = IPersonalSubscriptionSetupResponse<HostSubscription, HostCheckout>;
    expectTypeOf<{ subscription: HostSubscription; setup?: HostCheckout }>().toExtend<Bound>();
    expectTypeOf<Bound['setup']>().toEqualTypeOf<HostCheckout | undefined>();
    expectTypeOf<Bound>().toExtend<IPersonalSubscriptionSetupResponse>();
    expectTypeOf<{ setup: HostCheckout }>().not.toExtend<Bound>();
  });

  it('defaults to an opaque subscription and the minimal checkout', () => {
    expectTypeOf<IPersonalSubscriptionSetupResponse['subscription']>().toEqualTypeOf<unknown>();
    expectTypeOf<IPersonalSubscriptionSetupResponse['setup']>()
      .toEqualTypeOf<IPersonalSubscriptionSetupCardCheckout | undefined>();
    expectTypeOf<IPersonalSubscriptionSetupCardCheckout>()
      .toEqualTypeOf<{ readonly sessionID: string; readonly url: string }>();
  });
});
