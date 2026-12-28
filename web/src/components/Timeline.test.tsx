import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { TimelineDay, TimelineScore } from '../api/client';
import { Timeline, TimelineLegend, type TimelineProps } from './Timeline';

const scores: TimelineScore[] = [
  { day: 63, score: 0.2, band: 'low' },
  { day: 70, score: 0.6, band: 'elevated' },
  { day: 77, score: 0.8, band: 'high' },
  { day: 84, score: 0.9, band: 'high' },
];
const days: TimelineDay[] = [
  { day: 60, deposits_eur: 0 },
  { day: 70, deposits_eur: 300 },
  { day: 83, deposits_eur: 500, chase_sessions_n: 1 },
];
const base: TimelineProps = {
  playerId: 'S01',
  day: 84,
  dayZero: '2024-01-01',
  firstHighDay: 70,
  firstRuleDay: 77,
  scores,
  days,
};

const num = (e: Element | null, a: string) => Number(e?.getAttribute(a));
const setup = (p: Partial<TimelineProps> = {}) => render(<Timeline {...base} {...p} />).container;

describe('Timeline without scores', () => {
  const blind = () => setup({ scores: undefined, firstHighDay: null, firstRuleDay: null });

  it('draws deposit bars but no score line, dots or band cells', () => {
    const c = blind();
    expect(c.querySelectorAll('rect.dep')).toHaveLength(2);
    expect(c.querySelector('path.score-line')).toBeNull();
    expect(c.querySelector('.score-dot')).toBeNull();
    expect(c.querySelector('.band-cell')).toBeNull();
  });

  it('crops the viewBox above the deposits block, full height with scores', () => {
    const y = (c: Element) => Number(c.querySelector('svg')?.getAttribute('viewBox')?.split(' ')[1]);
    expect(y(blind())).toBeGreaterThan(0);
    expect(y(setup())).toBe(0);
  });

  it('has no band sentence in desc', () => {
    expect(blind().querySelector('desc')?.textContent).toBe(
      'Deposits per day for player S01 from 24 Feb 2024 to 25 Mar 2024.',
    );
  });

  it('lists only the deposit entries in the blind legend', () => {
    const { container } = render(<TimelineLegend blind />);
    expect(container.querySelectorAll('span')).toHaveLength(2);
    expect(container.textContent).toBe('Deposits per dayDay with a loss-chasing session');
  });
});

describe('Timeline', () => {
  it('draws one band cell per high or elevated week', () => {
    const c = setup();
    expect(c.querySelectorAll('rect.band-cell.elevated')).toHaveLength(1);
    expect(c.querySelectorAll('rect.band-cell.high')).toHaveLength(2);
  });

  it('covers the 7 days before its cutoff with a band cell', () => {
    const cell = setup().querySelector('rect.band-cell.elevated');
    expect(num(cell, 'x')).toBeCloseTo(48 + ((63 - 54) * 936) / 30);
    expect(num(cell, 'width')).toBeCloseTo((7 * 936) / 30);
  });

  it('draws deposit bars only for days with deposits, chase days marked', () => {
    const c = setup();
    expect(c.querySelectorAll('rect.dep')).toHaveLength(2);
    expect(c.querySelectorAll('rect.dep.chase')).toHaveLength(1);
  });

  it('draws each marker only when its day is set', () => {
    const c = setup({ firstRuleDay: null });
    expect(c.querySelector('.marker-high text')?.textContent).toBe('High from 11 Mar 2024');
    expect(c.querySelector('.marker-rule')).toBeNull();
    expect(setup().querySelector('.marker-rule text')?.textContent).toBe('First rule, 18 Mar 2024');
  });

  it('shades the days between the two markers, and nothing when one is missing or both match', () => {
    expect(setup().querySelector('rect.gap')).toHaveClass('model');
    expect(setup({ firstHighDay: 77, firstRuleDay: 70 }).querySelector('rect.gap')).not.toHaveClass('model');
    expect(setup({ firstRuleDay: null }).querySelector('rect.gap')).toBeNull();
    expect(setup({ firstHighDay: 77, firstRuleDay: 77 }).querySelector('rect.gap')).toBeNull();
  });

  it.each([
    [0, '200 €'],
    [300, '400 €'],
    [4750, '5,000 €'],
    [5001, '10,000 €'],
    [11312, '20,000 €'],
  ])('rounds the deposit axis for a %i € day up to %s', (eur, top) => {
    const labels = [...setup({ days: [{ day: 70, deposits_eur: eur }] }).querySelectorAll('text')].map(
      (t) => t.textContent,
    );
    expect(labels).toContain(top);
  });

  it('describes the data with dates in desc', () => {
    expect(setup().querySelector('desc')?.textContent).toBe(
      'Score and deposits per day for player S01 from 24 Feb 2024 to 25 Mar 2024. High band from 11 Mar 2024. First fixed rule on 18 Mar 2024.',
    );
    const none = setup({ firstHighDay: null, firstRuleDay: null }).querySelector('desc')?.textContent;
    expect(none).toMatch(/Not in the high band\. No fixed rule\.$/);
  });

  it('labels the cut-off with its date at the right edge', () => {
    const c = setup();
    expect(c.querySelector('.cutoff text')?.textContent).toBe('25 Mar 2024');
    expect(c.querySelector('.cutoff text')?.getAttribute('text-anchor')).toBe('end');
    expect(num(c.querySelector('.cutoff line'), 'x1')).toBe(984);
  });

  it('keeps marker labels on the cut-off line inside and on separate rows', () => {
    const c = setup({ firstHighDay: 84, firstRuleDay: 84 });
    const [cut, high, rule] = ['.cutoff', '.marker-high', '.marker-rule'].map((s) => c.querySelector(`${s} text`));
    expect(high?.getAttribute('text-anchor')).toBe('end');
    expect(rule?.getAttribute('text-anchor')).toBe('end');
    expect(new Set([cut, high, rule].map((t) => num(t, 'y'))).size).toBe(3);
  });

  it('starts the axis at the first activity day', () => {
    const c = setup({ day: 140, days: [{ day: 40, deposits_eur: 100 }] });
    expect(num(c.querySelector('rect.dep'), 'x')).toBeCloseTo(48 + (0.15 * 936) / 100);
    const labels = [...c.querySelectorAll('text')].map((t) => t.textContent);
    expect(labels).toContain('Mar 2024');
    expect(labels).not.toContain('Jan 2024');
  });

  it('widens an axis shorter than 30 days to the left', () => {
    const c = setup({ days: [{ day: 80, deposits_eur: 100 }] });
    expect(num(c.querySelector('rect.dep'), 'x')).toBeCloseTo(48 + (26.15 * 936) / 30);
  });

  it('renders empty activity and no scores without NaN', () => {
    const c = setup({ scores: [], days: [], firstHighDay: null, firstRuleDay: null });
    expect(c.querySelector('.band-cell')).toBeNull();
    expect(c.innerHTML).not.toContain('NaN');
  });

  it('puts the Score label in the left gutter', () => {
    const label = [...setup().querySelectorAll('svg.timeline text')].find((t) => t.textContent === 'Score');
    expect(label?.getAttribute('text-anchor')).toBe('end');
    expect(num(label ?? null, 'x')).toBeLessThan(48);
  });

  it.each([84, 1820])('keeps band cells and deposit bars left of the cut-off at day %i', (day) => {
    const c = setup({
      day,
      scores: [{ day, score: 0.9, band: 'high' }],
      days: [
        { day: 0, deposits_eur: 100 },
        { day: day - 1, deposits_eur: 100 },
      ],
    });
    const rects = [...c.querySelectorAll('rect.band-cell'), ...c.querySelectorAll('rect.dep')];
    expect(rects).toHaveLength(3);
    for (const r of rects) {
      expect(num(r, 'x')).toBeGreaterThanOrEqual(48);
      expect(num(r, 'x') + num(r, 'width')).toBeLessThanOrEqual(984.01);
    }
  });

  it('breaks the score line where a week is missing', () => {
    const s = (day: number): TimelineScore => ({ day, score: 0.5, band: 'low' });
    const gap = setup({ scores: [s(70), s(84)] });
    expect(gap.querySelectorAll('path.score-line')).toHaveLength(0);
    expect(gap.querySelectorAll('.score-dot')).toHaveLength(2);
    const joined = setup({ scores: [s(77), s(84)] });
    expect(joined.querySelectorAll('path.score-line')).toHaveLength(1);
    expect(joined.querySelectorAll('.score-dot')).toHaveLength(0);
    const two = setup({ scores: [s(49), s(56), s(70), s(77)] });
    expect(two.querySelectorAll('path.score-line')).toHaveLength(2);
  });

  it('draws a dot for a single isolated week', () => {
    const c = setup({ scores: [{ day: 77, score: 0.5, band: 'low' }] });
    expect(c.querySelectorAll('.score-dot')).toHaveLength(1);
  });

  it.each([
    [0.04, ['0', '0.02', '0.04']],
    [0.375, ['0', '0.2', '0.4']],
    [0.9, ['0', '0.5', '1']],
    [0, ['0', '0.005', '0.01']],
  ])('fits the score axis to a highest score of %f', (score, want) => {
    const c = setup({
      scores: [
        { day: 63, score, band: 'low' },
        { day: 77, score: 0, band: 'low' },
      ],
    });
    const texts = [...c.querySelectorAll('svg.timeline text')].map((t) => t.textContent);
    const at = texts.indexOf('Score');
    expect(texts.slice(at + 1, at + 4)).toEqual(want);
    expect(num(c.querySelector('.score-dot'), 'cy')).toBeGreaterThanOrEqual(34);
  });

  it('shows the legend', () => {
    const t = render(<TimelineLegend />).container.querySelector('.tl-legend')?.textContent ?? '';
    expect(t).not.toBe('');
    for (const s of ['Score', 'High band', 'Elevated band', 'Deposits per day', 'Day with a loss-chasing session'])
      expect(t).toContain(s);
  });
});

describe('Timeline marker labels', () => {
  it.each([
    ['in the middle', 70, 77],
    ['at the right edge', 77, 84],
    ['with the rule first', 84, 77],
  ])('puts high and rule of neighbouring weeks on different rows, %s', (_, firstHighDay, firstRuleDay) => {
    const c = setup({ firstHighDay, firstRuleDay });
    const [, top, width, height] = (c.querySelector('svg')?.getAttribute('viewBox') ?? '').split(' ').map(Number);
    const labels = ['.marker-high text', '.marker-rule text'].map((q) => c.querySelector(q));
    expect(Math.abs(num(labels[0], 'y') - num(labels[1], 'y'))).toBeGreaterThanOrEqual(12);
    for (const l of labels) {
      const left = num(l, 'x') - (l?.getAttribute('text-anchor') === 'end' ? 150 : 0);
      expect(left).toBeGreaterThanOrEqual(0);
      expect(left + 150).toBeLessThanOrEqual(width);
      expect(num(l, 'y') - 12).toBeGreaterThanOrEqual(top);
      expect(num(l, 'y')).toBeLessThanOrEqual(top + height);
    }
  });
});
