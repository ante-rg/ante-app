export type LeadPart = { before: string; bold?: string; after: string };

export function leadParts(
  firstHigh: number | null,
  firstRule: number | null,
  day: number,
  dateOf: (day: number) => string,
): LeadPart[] {
  const rule: LeadPart =
    firstRule === null
      ? { before: `No fixed rule has fired before ${dateOf(day)}.`, after: '' }
      : { before: 'First fixed rule fired on ', bold: dateOf(firstRule), after: '.' };
  if (firstHigh === null) {
    const head: LeadPart = { before: `Not in the high band up to ${dateOf(day)}.`, after: '' };
    if (firstRule !== null) return [head, rule];
    return [head, { before: 'Choose a later week to see if the model flags this player.', after: '' }];
  }
  const model: LeadPart = { before: 'Model flagged high on ', bold: dateOf(firstHigh), after: '.' };
  if (firstRule === null) return [model, rule];
  if (firstHigh === firstRule) return [model, rule, { before: 'Both in the same week.', after: '' }];
  return [
    model,
    rule,
    {
      before: `The ${firstHigh < firstRule ? 'model' : 'fixed rule'} was `,
      bold: `${Math.abs(firstRule - firstHigh)} days earlier`,
      after: '.',
    },
  ];
}
