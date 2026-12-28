import { scaleLinear } from '@visx/scale';
import { Bar, LinePath } from '@visx/shape';
import { useId } from 'react';
import type { TimelineDay, TimelineScore } from '../api/client';
import { calendarTicks, formatDay, formatEur } from '../format';

export type TimelineProps = {
  playerId: string;
  day: number;
  dayZero: string;
  firstHighDay: number | null;
  firstRuleDay: number | null;
  scores?: TimelineScore[];
  days: TimelineDay[];
};

const X0 = 48;
const X1 = 984;
const S_TOP = 34;
const S_BOT = 128;
const B_TOP = 136;
const B_BOT = 146;
const D_TOP = 190;
const D_BOT = 312;
const HEIGHT = D_BOT + 28;
const MIN_DAYS = 30;
const MIN_DEP_MAX = 200;
const MIN_SCORE_MAX = 0.01;
const LABEL_DROP = 14;
const END_ANCHOR_X = 830;

function roundAxisMax(max: number): number {
  const half = max / 2;
  const magnitude = 10 ** Math.floor(Math.log10(half));
  const step = [1, 2, 2.5, 5].find((m) => m * magnitude >= half) ?? 10;
  return 2 * step * magnitude;
}

function weekRuns(scores: TimelineScore[]) {
  const starts = scores.flatMap((s, i) => (i === 0 || s.day - scores[i - 1].day !== 7 ? [i] : []));
  return starts.map((start, n) => scores.slice(start, starts[n + 1]));
}

export function TimelineLegend({ blind }: { blind?: boolean }) {
  return (
    <div className="tl-legend">
      {!blind && (
        <>
          <span>
            <svg width="18" height="10" aria-hidden="true">
              <line x1="0" y1="5" x2="18" y2="5" stroke="currentColor" strokeWidth="2" />
            </svg>
            Score
          </span>
          <span>
            <i className="sw high" />
            High band
          </span>
          <span>
            <i className="sw elevated" />
            Elevated band
          </span>
        </>
      )}
      <span>
        <i className="sw dep" />
        Deposits per day
      </span>
      <span>
        <i className="sw chase" />
        Day with a loss-chasing session
      </span>
    </div>
  );
}

export function Timeline({ playerId, day, dayZero, firstHighDay, firstRuleDay, scores, days }: TimelineProps) {
  const id = useId();
  const from = Math.min(days[0]?.day ?? day, day - MIN_DAYS);
  const x = scaleLinear({ domain: [from, day], range: [X0, X1] });
  const date = (d: number) => formatDay(dayZero, d);
  const scoreMax = roundAxisMax(Math.max(MIN_SCORE_MAX, ...(scores ?? []).map((s) => s.score)));
  const ys = scaleLinear({ domain: [0, scoreMax], range: [S_BOT, S_TOP] });
  const bars = days.filter((d) => (d.deposits_eur ?? 0) > 0);
  const maxEur = Math.max(0, ...bars.map((d) => d.deposits_eur ?? 0));
  const depMax = roundAxisMax(Math.max(maxEur, MIN_DEP_MAX));
  const yd = scaleLinear({ domain: [0, depMax], range: [D_BOT, D_TOP] });
  const step = x(1) - x(0);
  const barW = Math.max(1.2, step * 0.7);
  const span = `for player ${playerId} from ${date(from)} to ${date(day)}.`;
  const desc = scores
    ? `Score and deposits per day ${span} ` +
      `${firstHighDay === null ? 'Not in the high band.' : `High band from ${date(firstHighDay)}.`} ` +
      `${firstRuleDay === null ? 'No fixed rule.' : `First fixed rule on ${date(firstRuleDay)}.`}`
    : `Deposits per day ${span}`;

  const top = scores ? S_TOP : D_TOP - 40;
  return (
    <svg
      className="timeline"
      viewBox={scores ? `0 0 1000 ${HEIGHT}` : `0 ${top - 30} 1000 ${HEIGHT - top + 30}`}
      role="img"
      aria-labelledby={`${id}-t`}
      aria-describedby={`${id}-d`}
    >
      <title id={`${id}-t`}>Activity timeline</title>
      <desc id={`${id}-d`}>{desc}</desc>
      {firstHighDay !== null && firstRuleDay !== null && firstHighDay !== firstRuleDay && (
        <rect
          className={firstHighDay < firstRuleDay ? 'gap model' : 'gap'}
          x={x(Math.min(firstHighDay, firstRuleDay))}
          width={Math.abs(x(firstRuleDay) - x(firstHighDay))}
          y={S_TOP}
          height={B_BOT - S_TOP}
        />
      )}
      {scores && (
        <>
          <text className="lbl" x={X0 - 8} y={20} textAnchor="end">
            Score
          </text>
          {[0, scoreMax / 2, scoreMax].map((t) => (
            <text key={t} x={X0 - 8} y={ys(t) + 4} textAnchor="end">
              {Number(t.toPrecision(3))}
            </text>
          ))}
          <line className="axis" x1={X0} y1={S_BOT} x2={X1} y2={S_BOT} />
          {weekRuns(scores).map((run) =>
            run.length === 1 ? (
              <circle
                key={run[0].day}
                className="score-dot"
                r={3}
                cx={x(run[0].day)}
                cy={ys(run[0].score)}
                fill="currentColor"
              />
            ) : (
              <LinePath key={run[0].day} className="score-line" data={run} x={(s) => x(s.day)} y={(s) => ys(s.score)} />
            ),
          )}
          <text x={X0 - 8} y={(B_TOP + B_BOT) / 2 + 4} textAnchor="end">
            Band
          </text>
          {scores.map((s) =>
            s.band === 'high' || s.band === 'elevated' ? (
              <rect
                key={s.day}
                className={`band-cell ${s.band}`}
                x={x(Math.max(from, s.day - 7))}
                width={x(s.day) - x(Math.max(from, s.day - 7))}
                y={B_TOP}
                height={B_BOT - B_TOP}
              />
            ) : null,
          )}
        </>
      )}
      {[0, depMax / 2, depMax].map((t) => (
        <g key={t}>
          <line className={t ? 'grid' : 'axis'} x1={X0} y1={yd(t)} x2={X1} y2={yd(t)} />
          <text x={X0 - 8} y={yd(t) + 4} textAnchor="end">
            {formatEur(t)}
          </text>
        </g>
      ))}
      {bars.map((d) => (
        <Bar
          key={d.day}
          className={(d.chase_sessions_n ?? 0) > 0 ? 'dep chase' : 'dep'}
          x={Math.max(X0, Math.min(x(d.day + 0.5) - barW / 2, X1 - barW))}
          width={barW}
          y={yd(d.deposits_eur ?? 0)}
          height={D_BOT - yd(d.deposits_eur ?? 0)}
        />
      ))}
      {calendarTicks(dayZero, from, day).map((t) => (
        <text key={t.day} x={x(t.day)} y={D_BOT + 18} textAnchor="middle">
          {t.label}
        </text>
      ))}
      {firstHighDay !== null && (
        <g className="marker-high">
          <line x1={x(firstHighDay)} y1={S_TOP - 6} x2={x(firstHighDay)} y2={D_BOT} />
          <text
            x={x(firstHighDay) + (x(firstHighDay) >= END_ANCHOR_X ? -5 : 5)}
            y={S_TOP - 6}
            textAnchor={x(firstHighDay) >= END_ANCHOR_X ? 'end' : 'start'}
          >
            High from {date(firstHighDay)}
          </text>
        </g>
      )}
      {firstRuleDay !== null && (
        <g className="marker-rule">
          <line x1={x(firstRuleDay)} y1={S_TOP - 6} x2={x(firstRuleDay)} y2={D_BOT} />
          <text
            x={x(firstRuleDay) + (x(firstRuleDay) >= END_ANCHOR_X ? -5 : 5)}
            y={S_TOP - 6 + (firstHighDay === null ? 0 : LABEL_DROP)}
            textAnchor={x(firstRuleDay) >= END_ANCHOR_X ? 'end' : 'start'}
          >
            First rule, {date(firstRuleDay)}
          </text>
        </g>
      )}
      <text className="lbl" x={X0} y={D_TOP - 14}>
        Deposits per day
      </text>
      <g className="cutoff">
        <line x1={X1} y1={top - 14} x2={X1} y2={D_BOT} />
        <text x={X1} y={top - 20} textAnchor="end">
          {date(day)}
        </text>
      </g>
    </svg>
  );
}
