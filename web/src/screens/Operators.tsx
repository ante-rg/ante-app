import { useQuery } from '@tanstack/react-query';
import { Link, useSearchParams } from 'react-router';
import { getOperators, type OperatorSummary } from '../api/client';
import { BandSquares, playersPerSquare } from '../components/BandSquares';
import { formatCount } from '../format';
import { useReplayDay } from '../replay/ReplayDay';

const COLUMNS = 8;

function Strip({ o, per }: { o: OperatorSummary; per: number }) {
  return <BandSquares className="pop pop-row" high={o.high} elevated={o.elevated} low={o.low} per={per} />;
}

export function OperatorsScreen() {
  const { day, week, dateOf } = useReplayDay();
  const blind = useSearchParams()[0].get('mode') === 'blind';
  const { data, isError, isPlaceholderData } = useQuery({
    queryKey: ['operators', day],
    queryFn: ({ signal }) => getOperators(day, signal),
    placeholderData: (prev, prevQuery) => (prevQuery && (prevQuery.queryKey[1] as number) <= day ? prev : undefined),
  });
  const per = playersPerSquare(Math.max(0, ...(data?.items.map((o) => o.players) ?? [])));

  return (
    <section className="screen" aria-labelledby="ops-title">
      <div className="qhead">
        <div>
          <h1 id="ops-title">Operators</h1>
          <p className="soft">
            Queue for {dateOf(data?.as_of_day ?? day)}. Each operator is ranked on its own: high is the top 5% of its
            queue, elevated is the rest of the top 20%. A score of 0 is always low.
            {per > 1 && ` Each square is ${per} players.`}
          </p>
        </div>
      </div>
      <div className="panel">
        {isError && !data ? (
          <p className="placeholder" role="alert">
            Can't load operators.
          </p>
        ) : (
          <>
            {isError && (
              <p className="more soft" role="alert">
                Can't refresh operators. Showing the last loaded rows.
              </p>
            )}
            <div className="tablewrap" aria-busy={isPlaceholderData}>
              <table>
                <thead>
                  <tr>
                    <th>Operator</th>
                    <th className="r">In the queue</th>
                    <th>Bands</th>
                    <th className="r">High</th>
                    <th className="r">Elevated</th>
                    <th className="r">Low</th>
                    <th className="r">Also flagged by rules</th>
                    <th className="r">Reviewed</th>
                  </tr>
                </thead>
                <tbody>
                  {data?.items.map((o) => (
                    <tr key={o.operator_code}>
                      <td>
                        <Link to={`/?operator=${o.operator_code}&week=${week}${blind ? '&mode=blind' : ''}`}>
                          {o.operator_code}
                        </Link>
                      </td>
                      <td className="r">{formatCount(o.players)}</td>
                      <td>
                        <Strip o={o} per={per} />
                      </td>
                      <td className="r">{formatCount(o.high)}</td>
                      <td className="r">{formatCount(o.elevated)}</td>
                      <td className="r">{formatCount(o.low)}</td>
                      <td className="r">{formatCount(o.flagged_by_rules_too)}</td>
                      <td className="r">{formatCount(o.reviewed)}</td>
                    </tr>
                  ))}
                  {!data && (
                    <tr>
                      <td colSpan={COLUMNS} className="soft">
                        Loading operators…
                      </td>
                    </tr>
                  )}
                  {data?.items.length === 0 && (
                    <tr>
                      <td colSpan={COLUMNS} className="soft">
                        No operators in this dataset.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </>
        )}
      </div>
    </section>
  );
}
