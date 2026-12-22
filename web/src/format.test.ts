import { afterEach, expect, it, vi } from 'vitest';
import { calendarTicks, dayToIso, formatDay, formatEur, isoToDay, outcomeLabel } from './format';

afterEach(() => vi.unstubAllEnvs());

it('formats euros with grouping and trailing sign', () => {
  expect(formatEur(9840)).toBe('9,840 €');
  expect(formatEur(0)).toBe('0 €');
  expect(formatEur(1234.6)).toBe('1,235 €');
});

it('labels outcomes, shortening only not enough data', () => {
  expect(outcomeLabel('intervention_needed')).toBe('Intervention needed');
  expect(outcomeLabel('no_concern')).toBe('No concern');
  expect(outcomeLabel('not_enough_data')).toBe('Not enough data to decide');
  expect(outcomeLabel('not_enough_data', true)).toBe('Not enough data');
  expect(outcomeLabel('intervention_needed', true)).toBe('Intervention needed');
  expect(outcomeLabel('no_concern', true)).toBe('No concern');
});

it.each([
  ['UTC', 0],
  ['America/New_York', 300],
  ['Pacific/Auckland', -720],
])('keeps the calendar day in %s', (tz, offset) => {
  vi.stubEnv('TZ', tz);
  expect(new Date(0).getTimezoneOffset()).toBe(offset);
  expect(dayToIso('2024-01-01', 84)).toBe('2024-03-25');
  expect(formatDay('2024-01-01', 84)).toBe('25 Mar 2024');
  expect(isoToDay('2024-01-01', '2024-03-25')).toBe(84);
});

it.each(['', 'abc', '2024-02-30', '25.03.2024', '2024-3-25'])('rejects "%s", which is not a date', (text) => {
  expect(isoToDay('2024-01-01', text)).toBeNull();
});

const labels = (from: number, to: number) => calendarTicks('2024-01-01', from, to).map((t) => t.label);

it('ticks every Monday up to 70 days', () => {
  expect(calendarTicks('2024-01-01', 56, 84)).toEqual([
    { day: 56, label: '26 Feb' },
    { day: 63, label: '4 Mar' },
    { day: 70, label: '11 Mar' },
    { day: 77, label: '18 Mar' },
    { day: 84, label: '25 Mar' },
  ]);
  expect(labels(14, 84)).toHaveLength(11);
  expect(labels(-23, 7)[0]).toBe('11 Dec');
});

it('ticks month starts on a longer axis', () => {
  expect(labels(0, 200)).toEqual(['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul'].map((m) => `${m} 2024`));
  expect(calendarTicks('2024-01-01', 0, 200)[1]).toEqual({ day: 31, label: 'Feb 2024' });
});

it('widens the month step, aligned to January, to at most 10 ticks', () => {
  const ticks = labels(40, 1860);
  expect(ticks.length).toBeLessThanOrEqual(10);
  expect(ticks.slice(0, 3)).toEqual(['Jul 2024', 'Jan 2025', 'Jul 2025']);
});
