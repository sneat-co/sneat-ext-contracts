import { IByUser, timestamp } from '@sneat/dto';
import { IHappeningSlot } from './happening';

export interface ICancellation {
  /** A Firestore timestamp as stored; an ISO 8601 string where a client materializes it. */
  readonly at: timestamp | string;
  readonly by: IByUser;
}

/** The linkage reference of the Contactus contact a reservation holds. */
export interface ISlotReservationResource {
  readonly module: 'contactus';
  readonly collection: 'contacts';
  readonly itemID: string; // a contact in the reservation's space, no '@spaceID' suffix
}

/**
 * The linkage reference of what holds a reservation, in the reservation's
 * space, e.g. { module: 'commitius', collection: 'orders', itemID: 'o_ab12' }.
 * Each consumer defines how its own records map onto a holder.
 * Each part is 1..64 bytes of UTF-8 without whitespace, control characters,
 * ':', '@' or '/' (hyphens are fine, e.g. 'chess-raiders').
 */
export interface ISlotReservationHolder {
  readonly module: string;
  readonly collection: string;
  readonly itemID: string;
}

/**
 * A hold of `resource` for `holder` over the half-open interval
 * [startsAt, startsAt + minutes), stored on one occurrence of a recurring
 * slot. It lies on the day record's local date. Every member of the space
 * can read it.
 *
 * A hold with `expiresAt` is an unconfirmed lease: from that instant on it
 * blocks nothing and should be shown as free, even while it is still
 * stored (the provider removes expired leases lazily). A hold without
 * `expiresAt` is confirmed.
 */
export interface ISlotReservation {
  /** Firestore timestamp (stored in UTC). */
  readonly startsAt: timestamp;
  readonly minutes: number;
  readonly resource: ISlotReservationResource;
  readonly holder: ISlotReservationHolder;
  readonly requestID: string;
  /** Firestore timestamp when an unconfirmed lease lapses; absent once confirmed. */
  readonly expiresAt?: timestamp;
}

export interface ISlotAdjustment {
  readonly canceled?: ICancellation;
  readonly adjustment?: IHappeningSlot;
  /** Reservations of this occurrence; they do not change its timing. */
  readonly reservations?: readonly ISlotReservation[];
  /**
   * The occurrence's applied recurring-schedule request IDs (cancel,
   * reschedule and the like; reservations record none). Present even when
   * nothing else is, e.g. after a change was reset.
   */
  readonly requestIDs?: readonly string[];
}

export interface IHappeningAdjustment {
  readonly slots: Readonly<Record<string, ISlotAdjustment>>;
}

export interface ICalendarDayBrief {
  /** Legacy clients may materialize these; the persisted DBO is keyed by date. */
  readonly spaceID?: string;
  readonly date?: string;
  readonly happeningIDs?: string[];
  readonly happeningAdjustments: Readonly<Record<string, IHappeningAdjustment>>;
}

export type ICalendarDayDbo = ICalendarDayBrief;
