import { useQuery } from '@tanstack/react-query';
import { useRef } from 'react';
import { Link, useLocation, useParams, useSearchParams } from 'react-router';
import { ApiError, getPlayer, getTimeline, type PlayerCase } from '../api/client';
import { BandChip } from '../components/BandChip';
import { ReviewPanel } from '../components/ReviewPanel';
import { Timeline, TimelineLegend } from '../components/Timeline';
import { formatCount, formatEur } from '../format';
import { useReplayDay } from '../replay/ReplayDay';
import { type LeadPart, leadParts } from './lead';

type CrumbState = { queueSearch?: string } | null;

function Crumb({ id, blind }: { id: string; blind: boolean }) {
  const state = useLocation().state as CrumbState;
  const { week } = useReplayDay();
  const q = new URLSearchParams(state?.queueSearch ?? '');
  q.set('week', week);
  if (blind) q.set('mode', 'blind');
  return (
    <p className="crumb">
      <Link to={`/?${q}`}>Review queue</Link> <span className="soft">/ {id}</span>
    </p>
  );
}

function Lead({ parts }: { parts: LeadPart[] }) {
  const [claim, ...rest] = parts.length === 3 ? [parts[2], parts[0], parts[1]] : parts;
  return (
    <div className="lead">
      <p className="claim">
        {claim.before.replace(/\.$/, '')}
        {claim.bold && <strong>{claim.bold}</strong>}
      </p>
      {rest.length > 0 && (
        <p className="lead-days">
          {rest.map((part) => (
            <span key={part.before}>
              {part.before}
              {part.bold && <strong>{part.bold}</strong>}
              {part.after}
            </span>
          ))}
        </p>
      )}
    </div>
  );
}

function Reasons({ p }: { p: PlayerCase }) {
  const { dateOf } = useReplayDay();
  const rules = p.rule_flags ?? [];
  const listed = !!p.reasons?.length;
  let title = 'Reasons';
  if (listed) title = p.band === 'low' ? 'What the score is based on' : 'Why this player is flagged';
  return (
    <div className="panel">
      <div className="panel-h">
        <h2>{title}</h2>
        {listed && <span className="example">Share of the score</span>}
      </div>
      <div className="panel-b">
        {p.reasons === undefined ? (
          <p className="soft">No score for this week, so there are no reasons.</p>
        ) : !listed ? (
          <p className="soft">The model gave no reasons for this score.</p>
        ) : (
          <ul className="reasons">
            {p.reasons.map((r) => (
              <li key={r.code}>
                <span>{r.text}</span>
                <span className="wbar">
                  <span style={{ width: `${r.weight * 100}%` }} />
                </span>
                <span className="soft">{Math.round(r.weight * 100)}%</span>
              </li>
            ))}
          </ul>
        )}
        <div className="rules">
          <strong>Fixed rules</strong>
          {rules.length === 0 ? (
            <p className="soft">No fixed rule has fired before {dateOf(p.as_of_day)}.</p>
          ) : (
            <ul>
              {rules.map((r) => (
                <li key={r.rule_id}>
                  {r.text}, first fired on {dateOf(r.first_day)}
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  );
}

export function PlayerCaseScreen() {
  const id = useParams().playerId ?? '';
  const { day, maxDay, dateOf, replay } = useReplayDay();
  const blind = useSearchParams()[0].get('mode') === 'blind';
  const mode = blind ? 'blind' : undefined;
  const placeholderData = <T,>(prev: T | undefined, q: { queryKey: readonly unknown[] } | undefined) =>
    q && q.queryKey[1] === id && q.queryKey[3] === mode && (q.queryKey[2] as number) <= day ? prev : undefined;
  const player = useQuery({
    queryKey: ['player', id, day, mode],
    queryFn: ({ signal }) => getPlayer(id, day, signal, mode),
    placeholderData,
  });
  const timeline = useQuery({
    queryKey: ['timeline', id, day, mode],
    queryFn: ({ signal }) => getTimeline(id, day, signal, mode),
    placeholderData,
  });
  const lastP = useRef<{ id: string; day: number; blind: boolean; data: PlayerCase }>(null);
  const lastTl = useRef<{ id: string; day: number; blind: boolean; data: NonNullable<typeof timeline.data> }>(null);
  if (player.data && !player.isPlaceholderData) lastP.current = { id, day, blind, data: player.data };
  if (timeline.data && !timeline.isPlaceholderData) lastTl.current = { id, day, blind, data: timeline.data };
  const kept = <T,>(r: { id: string; day: number; blind: boolean; data: T } | null) =>
    r && r.id === id && r.blind === blind && r.day <= day ? r.data : undefined;
  const notFound = player.error instanceof ApiError && player.error.code === 'not_found';
  const p = player.data ?? (player.isError && !notFound ? kept(lastP.current) : undefined);
  const tl = timeline.data ?? (timeline.isError ? kept(lastTl.current) : undefined);

  if (!p) {
    return (
      <section className="screen" aria-labelledby="c-title">
        <Crumb id={id} blind={blind} />
        <h1 id="c-title">Player {id}</h1>
        {notFound ? (
          <p className="placeholder">
            No history for player {id} before {dateOf(day)}.
          </p>
        ) : player.isError ? (
          <p className="placeholder" role="alert">
            Can't load this case.
          </p>
        ) : (
          <p className="placeholder">Loading the case…</p>
        )}
      </section>
    );
  }

  const shown = p.as_of_day;
  const lead = leadParts(p.first_high_day ?? null, p.first_rule_flag_day ?? null, shown, dateOf);
  const noLater = shown === maxDay && p.first_high_day == null && p.first_rule_flag_day == null;
  return (
    <section className="screen" aria-labelledby="c-title" aria-busy={player.isPlaceholderData}>
      <Crumb id={id} blind={blind} />
      {player.isError && (
        <p className="more soft" role="alert">
          Can't refresh this case. Showing the last loaded week.
        </p>
      )}
      <div className="case-h">
        <div>
          <h1 id="c-title">Player {p.player_id}</h1>
          <p className="soft">
            Operator {p.operator_code}. {formatCount(p.sessions_to_date)} sessions and {formatCount(p.deposits_to_date)}{' '}
            deposits before {dateOf(shown)}, {formatEur(p.deposits_eur_to_date ?? 0)} deposited.
            {p.last_active_day != null && ` Last active on ${dateOf(p.last_active_day)}.`}
          </p>
        </div>
        {!blind && (
          <div className="scorebox">
            {p.band === undefined ? (
              <span className="soft">Not in this week's queue</span>
            ) : (
              <>
                <BandChip band={p.band} />
                {p.score != null && <span className="score">{p.score.toFixed(2)}</span>}
                {p.rank != null && (
                  <span className="soft">
                    Rank {formatCount(p.rank)} of {formatCount(p.rank_of ?? 0)}
                  </span>
                )}
                <span className="soft scorebox-caption">Relative priority for review</span>
              </>
            )}
          </div>
        )}
      </div>

      <div className="panel">
        {!blind && <Lead parts={noLater ? lead.slice(0, 1) : lead} />}
        <div className="panel-h">
          <h2>Activity before {dateOf(shown)}</h2>
          <TimelineLegend blind={blind} />
        </div>
        <div className="panel-b">
          {tl && tl.as_of_day === p.as_of_day ? (
            <Timeline
              playerId={p.player_id}
              day={shown}
              dayZero={replay.day_zero}
              firstHighDay={blind ? null : (p.first_high_day ?? null)}
              firstRuleDay={blind ? null : (p.first_rule_flag_day ?? null)}
              scores={blind ? undefined : tl.scores}
              days={tl.days}
            />
          ) : timeline.isError ? (
            <p className="soft" role="alert">
              Can't load the timeline.
            </p>
          ) : (
            <p className="soft">Loading the timeline…</p>
          )}
        </div>
      </div>

      <div className={blind ? undefined : 'grid2'}>
        {!blind && <Reasons p={p} />}
        <ReviewPanel key={p.player_id} playerId={p.player_id} day={shown} mode={mode} />
      </div>
    </section>
  );
}
