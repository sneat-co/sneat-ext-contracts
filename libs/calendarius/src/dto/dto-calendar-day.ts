import { IByUser } from '@sneat/dto';
import { IHappeningSlot } from './happening';

export interface ICancellation {
  readonly at: string;
  readonly by: IByUser;
}

/**
 * A hold on one occurrence of a recurring slot: the half-open interval
 * [startsAt, startsAt + minutes) for `holder` (an opaque consumer reference,
 * e.g. "cmSessions/ab12"). It lies on the day record's local date.
 */
export interface ISlotReservation {
  /** UTC instant, e.g. "2026-12-21T10:00:00Z". */
  readonly startsAt: string;
  readonly minutes: number;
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
