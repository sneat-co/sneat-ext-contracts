/** The exact gated CommittedMe HTTP actions that can answer asynchronously.
 * These are HTTP names, never engine action names: a client polls with the same
 * name it posted to, and the server refuses every other name. */
export const COMMITTEDME_ASYNC_ACTION_NAMES = [
  'goal_book',
  'session_reschedule',
  'personal_subscribe',
  'admin_group_assign',
  'substitution_accept',
  'admin_approval_decide',
] as const;

export type CommittedMeAsyncActionName = (typeof COMMITTEDME_ASYNC_ACTION_NAMES)[number];

export function isCommittedMeAsyncActionName(value: string): value is CommittedMeAsyncActionName {
  return (COMMITTEDME_ASYNC_ACTION_NAMES as readonly string[]).includes(value);
}

/** `confirming` is never a success: nothing has been committed yet. */
export type CommittedMeAsyncStatus = 'confirming' | 'confirmed' | 'failed';

/** Follow-up work after a confirmed `admin_group_assign`. */
export type CommittedMePostAssignStatus = 'pending' | 'done';

/** Persisted outcome of one asynchronous request, keyed by actor, HTTP action
 * and requestID. This body, not the HTTP code, identifies an async answer: the
 * server also answers 202 for an unrelated needs-approval error. */
export interface ICommittedMeAsyncEnvelope {
  readonly status: CommittedMeAsyncStatus;
  readonly attemptID: string;
  readonly targetID: string;
  /** Set once `personal_subscribe` is confirmed. */
  readonly subscriptionID?: string;
  /** `admin_group_assign` only: the launch approval raised, if any. */
  readonly approvalID?: string;
  readonly approvalState?: string;
  /** `admin_group_assign` only. The mentors are already assigned while this is
   * `pending`; keep polling for the launch check, never resubmit. */
  readonly postAssign?: CommittedMePostAssignStatus;
  /** Terminal refusal, set when `status` is `failed`. */
  readonly errorCode?: string;
  readonly message?: string;
}

const ASYNC_STATUSES: readonly unknown[] = [
  'confirming', 'confirmed', 'failed',
] satisfies readonly CommittedMeAsyncStatus[];

const POST_ASSIGN_STATUSES: readonly unknown[] = [
  undefined, 'pending', 'done',
] satisfies readonly (CommittedMePostAssignStatus | undefined)[];

const OPTIONAL_STRING_FIELDS = [
  'subscriptionID', 'approvalID', 'approvalState', 'errorCode', 'message',
] as const satisfies readonly (keyof ICommittedMeAsyncEnvelope)[];

/** Tells an async envelope from an action's synchronous response body, which a
 * server with the async gate off still returns. Unknown fields are accepted. */
export function isCommittedMeAsyncEnvelope(value: unknown): value is ICommittedMeAsyncEnvelope {
  if (typeof value !== 'object' || value === null) {
    return false;
  }
  const body = value as Readonly<Record<string, unknown>>;
  return (
    ASYNC_STATUSES.includes(body['status']) &&
    typeof body['attemptID'] === 'string' &&
    typeof body['targetID'] === 'string' &&
    POST_ASSIGN_STATUSES.includes(body['postAssign']) &&
    OPTIONAL_STRING_FIELDS.every((field) => ['undefined', 'string'].includes(typeof body[field]))
  );
}

/** `async_action_status`: read-only lookup of a previously submitted request. */
export interface IAsyncActionStatusRequest {
  /** The HTTP action the request was posted to. */
  readonly action: CommittedMeAsyncActionName;
  /** The `requestID` of that original request, not a new one. */
  readonly requestID: string;
  /** Admin lookup of another user's request; omitted means the caller's own. */
  readonly userID?: string;
}

/** The exact persisted envelope. */
export type IAsyncActionStatusResponse = ICommittedMeAsyncEnvelope;

/** `personal_subscription_setup`: card setup for the caller's own subscription,
 * requested once `personal_subscribe` is confirmed. */
export interface IPersonalSubscriptionSetupRequest {
  /** `subscriptionID` from the confirmed envelope. */
  readonly subscriptionID: string;
  readonly requestID?: string;
}

/** Hosted Checkout redirect for saving a card. Hosts that read further wire
 * fields, such as the test/live `mode`, bind their own type as `TSetup`. */
export interface IPersonalSubscriptionSetupCardCheckout {
  readonly sessionID: string;
  readonly url: string;
}

/** The host binds its own subscription and setup DTOs, so they are not
 * duplicated here. */
export interface IPersonalSubscriptionSetupResponse<
  TSubscription = unknown,
  TSetup = IPersonalSubscriptionSetupCardCheckout,
> {
  readonly subscription: TSubscription;
  /** Omitted when no card needs to be saved. */
  readonly setup?: TSetup;
}
