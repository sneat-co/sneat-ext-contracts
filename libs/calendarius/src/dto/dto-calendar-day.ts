import { IByUser, timestamp } from '@sneat/dto';
import { IHappeningSlot } from './happening';

export interface ICancellation {
  readonly at: string;
  readonly by: IByUser;
}

/** The linkage reference of the Contactus contact a reservation holds. */
export interface ISlotReservationResource {
  readonly module: 'contactus';
  readonly collection: 'contacts';
  readonly itemID: string; // a contact in the reservation's space, no '@spaceID' suffix
}

/**
 * A hold of `resource` for `holder` (an opaque consumer reference, e.g.
 * "cmSessions/ab12") over the half-open interval
 * [startsAt, startsAt + minutes), stored on one occurrence of a recurring
 * slot. It lies on the day record's local date.
 */
export interface ISlotReservation {
  /** Firestore timestamp (stored in UTC). */
  readonly startsAt: timestamp;
  readonly minutes: number;
  readonly resource: ISlotReservationResource;
  readonly holder: string;
  readonly requestID: string;
}

export interface ISlotAdjustment {
  readonly canceled?: ICancellation;
  readonly adjustment?: IHappeningSlot;
  /** Reservations of this occurrence; they do not change its timing. */
  readonly reservations?: readonly ISlotReservation[];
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
