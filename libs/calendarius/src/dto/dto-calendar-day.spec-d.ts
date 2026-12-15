import { expectTypeOf, test } from 'vitest';
import { ICalendarDayBrief, ISlotAdjustment, ISlotReservation } from './dto-calendar-day';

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
  } as const;
  expectTypeOf(reservation).toExtend<ISlotReservation>();
  const day = {
    happeningIDs: ['hours'],
    happeningAdjustments: { hours: { slots: { '0': { reservations: [reservation] } } } },
  };
  expectTypeOf(day).toExtend<ICalendarDayBrief>();
  expectTypeOf<ISlotAdjustment['reservations']>().toEqualTypeOf<readonly ISlotReservation[] | undefined>();
  // Release-only, history-only and mixed adjustments are real snapshots too.
  const releaseOnly = { requestIDs: ['~released:commitius:orders:ab12:r1'] };
  const historyOnly = { requestIDs: ['cm-op-1'] };
  const mixed = { canceled: { at: '2026-10-22T10:00:00Z', by: { uid: 'u1' } }, reservations: [reservation], requestIDs: ['cm-op-1', '~released:commitius:orders:ab12:r1'] };
  expectTypeOf(releaseOnly).toExtend<ISlotAdjustment>();
  expectTypeOf(historyOnly).toExtend<ISlotAdjustment>();
  expectTypeOf(mixed).toExtend<ISlotAdjustment>();
  expectTypeOf({ happeningAdjustments: { hours: { slots: { '0': releaseOnly } } } }).toExtend<ICalendarDayBrief>();
  // A reservation's resource is always a Contactus contact.
  expectTypeOf({ ...reservation, resource: { ...reservation.resource, module: 'other' } }).not.toExtend<ISlotReservation>();
});
