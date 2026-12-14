interface BandSquaresProps {
  high: number;
  elevated: number;
  low: number;
  none: number;
  className: string;
  per?: number;
}

const MAX_SQUARES = 200;

export function playersPerSquare(total: number): number {
  return Math.max(1, Math.ceil(total / MAX_SQUARES));
}

function squares(n: number, per: number): number {
  return n > 0 ? Math.max(1, Math.round(n / per)) : 0;
}

export function BandSquares({ high, elevated, low, none, className, per = 1 }: BandSquaresProps) {
  const groups = [
    { cls: 'h', n: high },
    { cls: 'e', n: elevated },
    { cls: 'l', n: low },
    { cls: 'n', n: none },
  ];
  return (
    <div
      className={className}
      role="img"
      aria-label={`${high} high, ${elevated} elevated, ${low} low, ${none} with not enough data`}
    >
      {groups.flatMap((g) =>
        // biome-ignore lint/suspicious/noArrayIndexKey: static squares, never reordered
        Array.from({ length: squares(g.n, per) }, (_, i) => <i key={`${g.cls}${i}`} className={g.cls} />),
      )}
    </div>
  );
}
