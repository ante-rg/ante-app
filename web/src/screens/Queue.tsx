import { useQuery } from '@tanstack/react-query';
import type { KeyboardEvent } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router';
import { getQueue, type Queue, type QueueItem } from '../api/client';
import { BandChip } from '../components/BandChip';
import { BandSquares, playersPerSquare } from '../components/BandSquares';
import { Sparkline } from '../components/Sparkline';
import { formatCount, outcomeLabel } from '../format';
import { useReplayDay } from '../replay/ReplayDay';

const OPERATORS = ['P1', 'P2', 'P3', 'P4', 'P5'];

function playerTotal(c: Queue['counts']): number {
  return (c.high ?? 0) + (c.elevated ?? 0) + (c.low ?? 0);
}

const playerNoun = (n: number) => (n === 1 ? 'player' : 'players');

function emptyText(blind: boolean, operator?: string, reviewStatus?: string): string {
  if (!operator && !reviewStatus) {
    return blind ? 'No review sample to show.' : 'No players in the queue for this week.';
  }
  if (reviewStatus || blind) return 'No players match these filters. Choose "All operators" or another review status.';
  return 'No players match these filters. Choose "All operators" or another band.';
}

function Population({ counts, asOf }: { counts: Queue['counts']; asOf: number }) {
  const { minDay, dateOf } = useReplayDay();
  const { high = 0, elevated = 0, low = 0, new_high_since_previous_week: fresh } = counts;
  const groups = [
    { cls: 'h', n: high, label: 'high' },
    { cls: 'e', n: elevated, label: 'elevated' },
    { cls: 'l', n: low, label: 'low' },
  ];
  const total = playerTotal(counts);
  if (total === 0) return null;
  const per = playersPerSquare(total);
  return (
    <div className="panel panel-b">
      <div className="panel-h-row">
        <h2>
          All {formatCount(total)} {playerNoun(total)} in the queue by band, all operators
        </h2>
        <span className="example">{per === 1 ? 'Each square is one player' : `Each square is ${per} players`}</span>
      </div>
      <BandSquares className="pop" high={high} elevated={elevated} low={low} per={per} />
      <div className="popkey">
        {groups.map((g) => (
          <span key={g.cls}>
            <i className={g.cls} />
            <strong>{formatCount(g.n)}</strong> {g.label}
          </span>
        ))}
        {asOf > minDay && fresh !== undefined && (
          <span className="soft">
            <strong>{formatCount(fresh)}</strong> entered high since {dateOf(asOf - 7)}
          </span>
        )}
      </div>
    </div>
  );
}

function Row({ item, blind, blindCase }: { item: QueueItem; blind: boolean; blindCase?: number }) {
  const { week, dateOf } = useReplayDay();
  const navigate = useNavigate();
  const { search } = useLocation();
  const open = () =>
    navigate(`/players/${encodeURIComponent(item.player_id)}?week=${week}${blind ? '&mode=blind' : ''}`, {
      state: { queueSearch: search },
    });
  const onKeyDown = (e: KeyboardEvent<HTMLTableRowElement>) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === 'Enter') return open();
    const to =
      e.key === 'j'
        ? e.currentTarget.nextElementSibling
        : e.key === 'k'
          ? e.currentTarget.previousElementSibling
          : null;
    if (!(to instanceof HTMLElement)) return;
    e.preventDefault();
    to.focus();
  };
  const activeCell = <td className="r">{item.last_active_day != null && dateOf(item.last_active_day)}</td>;
  const reviewCell = (
    <td>
      {item.last_outcome ? (
        <span className="status-ok">{outcomeLabel(item.last_outcome, true)}</span>
      ) : (
        <span className="status-pending">To review</span>
      )}
    </td>
  );
  return (
    <tr className="go" tabIndex={0} aria-label={`Open case ${item.player_id}`} onClick={open} onKeyDown={onKeyDown}>
      {blindCase ? (
        <>
          <td>{blindCase}</td>
          <td className="pid">{item.player_id}</td>
          <td>{item.operator_code}</td>
          <td className="r">{item.as_of_day != null && dateOf(item.as_of_day)}</td>
          {activeCell}
          {reviewCell}
        </>
      ) : (
        <>
          <td className="r">
            {item.rank != null && item.rank_of != null && `${formatCount(item.rank)} of ${formatCount(item.rank_of)}`}
          </td>
          <td className="pid">{item.player_id}</td>
          <td>{item.operator_code}</td>
          <td>{item.band && <BandChip band={item.band} />}</td>
          <td className="r">{item.score == null ? '' : item.score.toFixed(2)}</td>
          <td>{item.score_trend && <Sparkline values={item.score_trend} />}</td>
          <td className="reason">{item.main_reason}</td>
          <td>{item.flagged_by_rules ? 'Also flagged' : <span className="soft">Not flagged</span>}</td>
          {activeCell}
          {reviewCell}
        </>
      )}
    </tr>
  );
}

export function QueueScreen() {
  const { day, dateOf } = useReplayDay();
  const [params, setParams] = useSearchParams();
  const rawOperator = params.get('operator');
  const operator = OPERATORS.find((o) => o === rawOperator);
  const band = params.get('band') === 'high,elevated' ? 'high,elevated' : 'high';
  const rawReview = params.get('review');
  const reviewStatus = rawReview === 'pending' || rawReview === 'reviewed' ? rawReview : undefined;
  const blind = params.get('mode') === 'blind';

  const setParam = (key: string, value: string | null) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (value === null) next.delete(key);
        else next.set(key, value);
        return next;
      },
      { replace: true },
    );

  const { data, isError, isPlaceholderData } = useQuery({
    queryKey: ['queue', day, operator, blind ? undefined : band, reviewStatus, blind],
    queryFn: ({ signal }) =>
      getQueue(
        blind
          ? { asOfDay: day, operator, reviewStatus, mode: 'blind' }
          : { asOfDay: day, operator, band, reviewStatus },
        signal,
      ),
    placeholderData: (prev, prevQuery) =>
      prevQuery && prevQuery.queryKey[5] === blind && (prevQuery.queryKey[1] as number) <= day ? prev : undefined,
  });
  const shown = data?.as_of_day ?? day;

  return (
    <section className="screen" aria-labelledby="q-title">
      <div className="qhead">
        <div>
          <h1 id="q-title">Review queue</h1>
          <p className="soft">
            {blind ? (
              'The fixed review sample. Each case is judged as of its own week.'
            ) : (
              <>
                {data ? `${formatCount(playerTotal(data.counts))} ${playerNoun(playerTotal(data.counts))}` : 'Players'}{' '}
                from 5 operators in the queue for {dateOf(shown)}. Each operator has its own queue. The score is a
                relative priority for human review, not a diagnosis.
              </>
            )}
          </p>
        </div>
      </div>

      {data && !blind && <Population counts={data.counts} asOf={data.as_of_day} />}

      <div className="panel">
        <div className="filters">
          <label className="field" htmlFor="op">
            Operator
            <select id="op" value={operator ?? ''} onChange={(e) => setParam('operator', e.target.value || null)}>
              <option value="">All operators</option>
              {OPERATORS.map((o) => (
                <option key={o}>{o}</option>
              ))}
            </select>
          </label>
          {!blind && (
            <div className="field">
              Band
              <fieldset className="seg" aria-label="Band">
                <button type="button" aria-pressed={band === 'high'} onClick={() => setParam('band', null)}>
                  High
                </button>
                <button
                  type="button"
                  aria-pressed={band === 'high,elevated'}
                  onClick={() => setParam('band', 'high,elevated')}
                >
                  High and elevated
                </button>
              </fieldset>
            </div>
          )}
          <div className="field">
            Review
            <fieldset className="seg" aria-label="Review status">
              <button type="button" aria-pressed={!reviewStatus} onClick={() => setParam('review', null)}>
                All
              </button>
              <button
                type="button"
                aria-pressed={reviewStatus === 'pending'}
                onClick={() => setParam('review', 'pending')}
              >
                To review
              </button>
              <button
                type="button"
                aria-pressed={reviewStatus === 'reviewed'}
                onClick={() => setParam('review', 'reviewed')}
              >
                Reviewed
              </button>
            </fieldset>
          </div>
          <label className="switch" id="blindlbl">
            <button
              type="button"
              role="switch"
              aria-checked={blind}
              aria-labelledby="blindlbl"
              onClick={() => setParam('mode', blind ? null : 'blind')}
            />
            Blind review
          </label>
        </div>
        {blind && (
          <p className="blindnote">
            Blind review shows the fixed review sample in random order. The server leaves out score, band, rank and
            reasons, so you judge each case from its activity alone. A case shows activity before its own week, whatever
            week is selected.
          </p>
        )}

        {isError && !data ? (
          <p className="placeholder" role="alert">
            Can't load the queue.
          </p>
        ) : (
          <>
            {isError && (
              <p className="more soft" role="alert">
                Can't refresh the queue. Showing the last loaded rows.
              </p>
            )}
            <div className="tablewrap" aria-busy={isPlaceholderData}>
              <table>
                <thead>
                  {blind ? (
                    <tr>
                      <th>Case</th>
                      <th>Player</th>
                      <th>Operator</th>
                      <th className="r">Week</th>
                      <th className="r">Last active</th>
                      <th>Your review</th>
                    </tr>
                  ) : (
                    <tr>
                      <th className="r">Rank</th>
                      <th>Player</th>
                      <th>Operator</th>
                      <th>Band</th>
                      <th className="r">Score</th>
                      <th>Last 12 weeks</th>
                      <th>Main reason</th>
                      <th>Rules</th>
                      <th className="r">Last active</th>
                      <th>Review</th>
                    </tr>
                  )}
                </thead>
                <tbody>
                  {data?.items.map((item, i) => (
                    <Row key={item.player_id} item={item} blind={blind} blindCase={blind ? i + 1 : undefined} />
                  ))}
                  {!data && (
                    <tr>
                      <td colSpan={blind ? 6 : 10} className="soft">
                        Loading the queue…
                      </td>
                    </tr>
                  )}
                  {data?.items.length === 0 && (
                    <tr>
                      <td colSpan={blind ? 6 : 10} className="soft">
                        {emptyText(blind, operator, reviewStatus)}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
            {data && blind && (
              <p className="more soft">
                {data.items.length} {data.items.length === 1 ? 'case' : 'cases'} in the review sample shown.
              </p>
            )}
            {data && !blind && (
              <p className="more soft">
                {data.items.length} {playerNoun(data.items.length)} shown.
              </p>
            )}
          </>
        )}
      </div>
    </section>
  );
}
