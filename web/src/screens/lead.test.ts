import { describe, expect, it } from 'vitest';
import { formatDay } from '../format';
import { type LeadPart, leadParts } from './lead';

const md = (ps: LeadPart[]) => ps.map((p) => p.before + (p.bold ? `**${p.bold}**` : '') + p.after).join(' ');
const parts = (high: number | null, rule: number | null) =>
  md(leadParts(high, rule, 28, (d) => formatDay('2026-10-19', d)));

describe('leadParts', () => {
  it('neither fired', () => {
    expect(parts(null, null)).toBe(
      'Not in the high band up to 16 Nov 2026. Choose a later week to see if the model flags this player.',
    );
  });
  it('rule only', () => {
    expect(parts(null, 21)).toBe('Not in the high band up to 16 Nov 2026. First fixed rule fired on **9 Nov 2026**.');
  });
  it('model only', () => {
    expect(parts(0, null)).toBe('Model flagged high on **19 Oct 2026**. No fixed rule has fired before 16 Nov 2026.');
  });
  it('model earlier', () => {
    expect(parts(0, 21)).toBe(
      'Model flagged high on **19 Oct 2026**. First fixed rule fired on **9 Nov 2026**. The model was **21 days earlier**.',
    );
    expect(parts(0, 7)).toContain('The model was **7 days earlier**.');
  });
  it('rule earlier', () => {
    expect(parts(21, 0)).toContain('The fixed rule was **21 days earlier**.');
  });
  it('same week', () => {
    expect(parts(0, 0)).toContain('Both in the same week.');
  });
});
