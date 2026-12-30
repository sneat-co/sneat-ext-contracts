import { expectTypeOf, test } from 'vitest';
import { ICalendarDayBrief, ICalendarDayDbo, ICalendarDaySnapshot, IMovedHere, ISlotAdjustment, ISlotReservation } from './dto-calendar-day';

// Type-checked by vitest (typecheck in vite.config.ts): a day record as a
// Firestore snapshot delivers it must fit the published DTOs, so consumers
// can read reservations without casting through unknown.
test('a Firestore day snapshot with reservations fits ICalendarDayBrief', () => {
  const reservation = {
    startsAt: { seconds: 1792688400, nanoseconds: 0 },
    minutes: 30,
    resource: { module: 'contactus', collection: 'contacts', itemID: 'c_ana' },
    holder: { module: 'chess-raiders', collection: 'sessions', itemID: 'cm-personal-a1b2c3d4e5f60708' },
    requestID: 'r1',
    expiresAt: { seconds: 1792690200, nanoseconds: 0 },
    leaseID: 'KZ3N7Q2X5V4RWHJ6PA0TCMDB8E',
  } as const;
  const confirmed = { ...reservation, expiresAt: undefined };
  expectTypeOf(confirmed).toExtend<ISlotReservation>();
  expectTypeOf(reservation).toExtend<ISlotReservation>();
  const day = {
    happeningIDs: ['hours'],
    happeningAdjustments: { hours: { slots: { '0': { reservations: [reservation] } } } },
  };
  expectTypeOf(day).toExtend<ICalendarDayBrief>();
  expectTypeOf<ISlotAdjustment['reservations']>().toEqualTypeOf<readonly ISlotReservation[] | undefined>();
  // History-only and mixed adjustments are real snapshots too; a stored
  // cancellation's time is a Firestore timestamp.
  const historyOnly = { requestIDs: ['cm-op-1'] };
  const mixed = {
    canceled: { at: { seconds: 1792688400, nanoseconds: 0 }, by: { uid: 'u1' } },
    reservations: [reservation, confirmed],
    requestIDs: ['cm-op-1'],
  };
  expectTypeOf(historyOnly).toExtend<ISlotAdjustment>();
  expectTypeOf(mixed).toExtend<ISlotAdjustment>();
  expectTypeOf({ ...mixed, canceled: { ...mixed.canceled, at: '2026-10-22T10:00:00Z' } }).toExtend<ISlotAdjustment>();
  expectTypeOf({ happeningAdjustments: { hours: { slots: { '0': historyOnly } } } }).toExtend<ICalendarDayBrief>();
  // Every stored hold carries its lease ID.
  expectTypeOf<Omit<typeof reservation, 'leaseID'>>().not.toExtend<ISlotReservation>();
  // A reservation's resource is always a Contactus contact.
  expectTypeOf({ ...reservation, resource: { ...reservation.resource, module: 'other' } }).not.toExtend<ISlotReservation>();
});

test('a destination day snapshot exposes incoming moves with stable identity', () => {
  const moved = {
    happeningID: 'hours',
    slotID: '0',
    originalDate: '2026-10-22',
    start: { date: '2027-01-19', time: '23:30' },
    end: { date: '2027-01-20', time: '00:30' },
    timeZone: 'Europe/Dublin',
  } as const;
  const snapshot = { movedHere: [moved] } as const;
  expectTypeOf(snapshot).toExtend<ICalendarDaySnapshot>();
  expectTypeOf(snapshot).not.toExtend<ICalendarDayDbo>();
  const day = { ...snapshot, happeningAdjustments: {} };
  const canceledDay = { ...day, movedHere: [{ ...moved, canceled: true }] } as const;
  expectTypeOf(day).toExtend<ICalendarDayBrief>();
  expectTypeOf(canceledDay).toExtend<ICalendarDayBrief>();
  expectTypeOf<ICalendarDayBrief['movedHere']>().toEqualTypeOf<readonly IMovedHere[] | undefined>();
  expectTypeOf<Omit<typeof moved, 'originalDate'>>().not.toExtend<IMovedHere>();
  expectTypeOf({ ...moved, start: { time: '23:30' } }).not.toExtend<IMovedHere>();
  expectTypeOf({ ...moved, canceled: false }).not.toExtend<IMovedHere>();
});
