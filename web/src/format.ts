import type { Outcome } from './api/client';

const whole = new Intl.NumberFormat('en-GB', { maximumFractionDigits: 0 });

const DAY_MS = 86_400_000;
const dayMonthYear = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  timeZone: 'UTC',
});

const dayMs = (dayZero: string, day: number) => Date.parse(dayZero) + day * DAY_MS;

export function dayToIso(dayZero: string, day: number): string {
  return new Date(dayMs(dayZero, day)).toISOString().slice(0, 10);
}

export function isoToDay(dayZero: string, iso: string): number | null {
  const ms = Date.parse(iso);
  if (Number.isNaN(ms) || new Date(ms).toISOString().slice(0, 10) !== iso) return null;
  return (ms - Date.parse(dayZero)) / DAY_MS;
}

export function formatDay(dayZero: string, day: number): string {
  return dayMonthYear.format(dayMs(dayZero, day));
}

const dayMonth = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
const monthYear = new Intl.DateTimeFormat('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' });

export function calendarTicks(dayZero: string, from: number, to: number): { day: number; label: string }[] {
  if (to - from <= 70) {
    const first = Math.ceil(from / 7) * 7;
    return Array.from({ length: Math.floor((to - first) / 7) + 1 }, (_, i) => ({
      day: first + 7 * i,
      label: dayMonth.format(dayMs(dayZero, first + 7 * i)),
    }));
  }
  const start = new Date(dayMs(dayZero, from));
  const months: number[] = [];
  for (let m = start.getUTCMonth(); Date.UTC(start.getUTCFullYear(), m) <= dayMs(dayZero, to); m++) {
    const ms = Date.UTC(start.getUTCFullYear(), m);
    if (ms >= start.getTime()) months.push(ms);
  }
  const every = (step: number) => months.filter((ms) => new Date(ms).getUTCMonth() % step === 0);
  const step = [1, 2, 3, 6].find((s) => every(s).length <= 10) ?? 12;
  return every(step).map((ms) => ({ day: (ms - Date.parse(dayZero)) / DAY_MS, label: monthYear.format(ms) }));
}

export function formatCount(n: number): string {
  return whole.format(n);
}

export function formatScore(score: number): string {
  return score.toFixed(3);
}

export function formatEur(n: number): string {
  return `${whole.format(Math.round(n))} €`;
}

const OUTCOME_LABELS: Record<Outcome, string> = {
  intervention_needed: 'Intervention needed',
  no_concern: 'No concern',
  not_enough_data: 'Not enough data to decide',
};

export function outcomeLabel(o: Outcome, short = false): string {
  return short && o === 'not_enough_data' ? 'Not enough data' : OUTCOME_LABELS[o];
}
