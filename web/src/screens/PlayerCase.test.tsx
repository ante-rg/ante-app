import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mockApi, renderApp, replayBody } from '../test/render';

const meta = { model_version: 'test-v0', dataset_version: null, feature_set_version: null, capacity: 10 };
const playerBody = {
  player_id: 'S01',
  operator_code: 'P3',
  as_of_day: 84,
  last_active_day: 81,
  days_observed: 80,
  sessions_to_date: 120,
  deposits_to_date: 40,
  deposits_eur_to_date: 640,
  score: 0.91,
  band: 'high',
  rank: 3,
  rank_of: 412,
  first_high_day: 77,
  first_rule_flag_day: null,
  reasons: [{ code: 'chase', text: 'Deposited during losing sessions', weight: 0.46 }],
  rule_flags: [{ rule_id: 'dep30', text: 'Deposits over 2,000 € in 30 days', first_day: 77 }],
  meta,
};
const timelineBody = {
  player_id: 'S01',
  as_of_day: 84,
  first_high_day: 77,
  first_rule_flag_day: null,
  days: [{ day: 60, deposits_eur: 200 }],
  scores: [
    { day: 70, score: 0.1, band: 'low' },
    { day: 77, score: 0.9, band: 'high' },
  ],
  meta,
};

const api = (player: Record<string, unknown> = {}, extra: Record<string, { status: number; body: unknown }> = {}) =>
  mockApi({
    '/api/v1/replay': { status: 200, body: replayBody },
    '/api/v1/players/S01': { status: 200, body: { ...playerBody, ...player } },
    '/api/v1/players/S01/timeline': { status: 200, body: timelineBody },
    '/api/v1/players/S01/reviews': { status: 200, body: { items: [] } },
    ...extra,
  });

const urls = (mock: ReturnType<typeof api>) =>
  mock.mock.calls.map((c) => String(c[0])).filter((u) => !u.includes('/reviews'));

afterEach(() => vi.unstubAllGlobals());

const blindPlayer = {
  player_id: 'S01',
  operator_code: 'P3',
  as_of_day: 84,
  last_active_day: 81,
  days_observed: 80,
  sessions_to_date: 120,
  deposits_to_date: 40,
  deposits_eur_to_date: 640,
  meta,
};
const blindTimeline = { player_id: 'S01', as_of_day: 84, days: [{ day: 60, deposits_eur: 200 }], meta };
const blindApi = () =>
  mockApi({
    '/api/v1/replay': { status: 200, body: replayBody },
    '/api/v1/players/S01': { status: 200, body: blindPlayer },
    '/api/v1/players/S01/timeline': { status: 200, body: blindTimeline },
    '/api/v1/players/S01/reviews': { status: 200, body: { items: [] } },
  });

describe('PlayerCaseScreen blind', () => {
  it('sends mode=blind on every request and hides score, lead and reasons', async () => {
    const mock = blindApi();
    renderApp('/players/S01?week=2024-03-25&mode=blind');
    expect(await screen.findByText(/before 25 Mar 2024, 640/)).toBeInTheDocument();
    await screen.findByRole('heading', { name: 'Activity before 25 Mar 2024' });
    await screen.findByText('None yet.');
    const all = mock.mock.calls.map((c) => String(c[0])).filter((u) => u.includes('/players/'));
    expect(all.length).toBeGreaterThanOrEqual(3);
    for (const u of all) expect(u).toContain('mode=blind');
    expect(document.querySelector('.scorebox')).toBeNull();
    expect(document.querySelector('.lead')).toBeNull();
    expect(screen.queryByText('Relative priority for review')).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Why this player is flagged' })).not.toBeInTheDocument();
    expect(screen.queryByText('Fixed rules')).not.toBeInTheDocument();
    expect(document.querySelector('svg[role=img]')).toBeInTheDocument();
    expect(document.querySelector('.tl-legend')?.textContent).not.toContain('Score');
  });

  it('never says a blind player is not in the queue', async () => {
    blindApi();
    renderApp('/players/S01?mode=blind');
    await screen.findByText('None yet.');
    await screen.findByRole('heading', { name: 'Activity before 25 Mar 2024' });
    expect(document.body.textContent).not.toMatch(/Not in this week's queue|No score for this week/);
  });

  it('does not wrap the lone review panel in grid2', async () => {
    blindApi();
    renderApp('/players/S01?week=2024-03-25&mode=blind');
    await screen.findByText('None yet.');
    expect(document.querySelector('.grid2')).toBeNull();
  });

  it('draws no score line or lead marker even if the timeline response carries them', async () => {
    mockApi({
      '/api/v1/replay': { status: 200, body: replayBody },
      '/api/v1/players/S01': { status: 200, body: { ...blindPlayer, first_high_day: 4 } },
      '/api/v1/players/S01/timeline': { status: 200, body: timelineBody },
      '/api/v1/players/S01/reviews': { status: 200, body: { items: [] } },
    });
    renderApp('/players/S01?week=2024-03-25&mode=blind');
    await screen.findByRole('heading', { name: 'Activity before 25 Mar 2024' });
    await screen.findByText('None yet.');
    expect(screen.queryByText(/High from/)).toBeNull();
    expect(document.querySelector('svg[role=img]')?.textContent).not.toMatch(/score/i);
  });

  it('keeps mode=blind in the crumb', async () => {
    blindApi();
    renderApp('/players/S01?week=2024-03-25&mode=blind');
    await screen.findByText(/Operator P3/);
    expect(document.querySelector('.crumb a')).toHaveAttribute('href', '/?week=2024-03-25&mode=blind');
  });

  it('keeps mode=blind after the replay day changes', async () => {
    const mock = blindApi();
    const { router } = renderApp('/players/S01?week=2024-03-25&mode=blind');
    await screen.findByText(/Operator P3/);
    fireEvent.change(screen.getByLabelText(/Note/), { target: { value: 'draft' } });
    await act(() => router.navigate('/players/S01?week=2024-03-18&mode=blind'));
    expect(screen.getByLabelText(/Note/)).toHaveValue('draft');
    await waitFor(() => expect(urls(mock).filter((u) => u.includes('as_of_day=77'))).toHaveLength(2));
    for (const u of urls(mock).filter((x) => x.includes('/players/'))) expect(u).toContain('mode=blind');
  });

  it('shows and saves the case at its own week, not the selected one', async () => {
    const mock = blindApi();
    renderApp('/players/S01?week=2024-03-11&mode=blind');
    await screen.findByRole('heading', { name: 'Activity before 25 Mar 2024' });
    expect(screen.getByText('Saved for 25 Mar 2024')).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText(/No concern/));
    fireEvent.click(screen.getByRole('button', { name: 'Save review' }));
    const calls = () => mock.mock.calls as unknown as [RequestInfo | URL, RequestInit?][];
    await waitFor(() => expect(calls().some((c) => c[1]?.method === 'POST')).toBe(true));
    expect(JSON.parse(String(calls().find((c) => c[1]?.method === 'POST')?.[1]?.body)).as_of_day).toBe(84);
  });

  it('says a player is not in the review sample', async () => {
    mockApi({
      '/api/v1/replay': { status: 200, body: replayBody },
      '/api/v1/players/S01': { status: 404, body: { code: 'not_found', message: 'Player not found' } },
      '/api/v1/players/S01/timeline': { status: 404, body: { code: 'not_found', message: 'Player not found' } },
    });
    renderApp('/players/S01?mode=blind');
    expect(await screen.findByText('Player S01 is not in the review sample.')).toBeInTheDocument();
  });

  it('saves a blind review', async () => {
    const mock = blindApi();
    renderApp('/players/S01?week=2024-03-25&mode=blind');
    await screen.findByText('None yet.');
    mock.mockImplementation(async (_i: RequestInfo | URL, init?: RequestInit) =>
      init?.method === 'POST'
        ? new Response(JSON.stringify({ id: 1, ...JSON.parse(String(init.body)) }), { status: 201 })
        : new Response(JSON.stringify({ items: [] }), { status: 200 }),
    );
    fireEvent.click(screen.getByLabelText(/No concern/));
    fireEvent.click(screen.getByRole('button', { name: 'Save review' }));
    const calls = () => mock.mock.calls as unknown as [RequestInfo | URL, RequestInit?][];
    await waitFor(() => expect(calls().some((c) => c[1]?.method === 'POST')).toBe(true));
    expect(JSON.parse(String(calls().find((c) => c[1]?.method === 'POST')?.[1]?.body)).mode).toBe('blind');
  });

  it('keeps mode=blind on the Review queue nav link only in blind mode', async () => {
    blindApi();
    const { router } = renderApp('/players/S01?week=2024-03-25&mode=blind');
    await screen.findByText(/Operator P3/);
    const link = () =>
      within(screen.getByRole('navigation', { name: 'Main' })).getByRole('link', { name: 'Review queue' });
    expect(link().getAttribute('href')).toContain('mode=blind');
    await act(() => router.navigate('/players/S01?week=2024-03-25'));
    expect(link().getAttribute('href')).not.toContain('mode=blind');
  });

  it('leaves the normal URL without mode', async () => {
    const mock = api();
    renderApp('/players/S01?week=2024-03-25');
    await screen.findByText(/Operator P3/);
    expect(urls(mock).every((u) => !u.includes('mode='))).toBe(true);
  });
});

describe('PlayerCaseScreen', () => {
  it('renders the header, lead, timeline, reasons and rules', async () => {
    api();
    renderApp('/players/S01?week=2024-03-25');
    expect(
      await screen.findByText(
        'Operator P3. 120 sessions and 40 deposits before 25 Mar 2024, 640 € deposited. Last active on 22 Mar 2024.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Player S01' })).toBeInTheDocument();
    expect(screen.getByText('0.910')).toBeInTheDocument();
    expect(screen.getByText('Rank 3 of 412')).toBeInTheDocument();
    expect(screen.getByText('Relative priority for review')).toBeInTheDocument();
    expect(screen.getByText(/Model flagged high on/)).toHaveTextContent('Model flagged high on 18 Mar 2024');
    expect(await screen.findByRole('heading', { name: 'Activity before 25 Mar 2024' })).toBeInTheDocument();
    expect(document.querySelector('svg[role=img]')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Why this player is flagged' })).toBeInTheDocument();
    expect(screen.getByText('Deposited during losing sessions')).toBeInTheDocument();
    expect(document.querySelector('.grid2 > .panel .reasons')).toBeInTheDocument();
    expect(screen.getByText('Deposits over 2,000 € in 30 days, first fired on 18 Mar 2024')).toBeInTheDocument();
  });

  it('lists the reasons in the order given, without weights', async () => {
    const reasons = [
      { code: 'a', text: 'First reason', weight: 1.7 },
      { code: 'b', text: 'Second reason', weight: 0.4 },
    ];
    api({ reasons });
    renderApp('/players/S01');
    await screen.findByText('First reason');
    const items = [...document.querySelectorAll('ol.reasons li')].map((li) => li.textContent);
    expect(items).toEqual(['First reason', 'Second reason']);
    expect(document.querySelector('.grid2')?.textContent).not.toContain('%');
  });

  it('leads with how much earlier the model was when both days are known', async () => {
    api({ first_high_day: 63, first_rule_flag_day: 84 });
    renderApp('/players/S01');
    await screen.findByText(/Operator P3/);
    expect(document.querySelector('.claim')?.textContent).toBe('The model was 21 days earlier');
    expect(document.querySelector('.lead-days')?.textContent).toBe(
      'Model flagged high on 4 Mar 2024.First fixed rule fired on 25 Mar 2024.',
    );
  });

  it('renders the review panel', async () => {
    api();
    renderApp('/players/S01');
    expect(await screen.findByRole('heading', { name: 'Your review' })).toBeInTheDocument();
    expect(screen.getByText('Saved for 25 Mar 2024')).toBeInTheDocument();
  });

  it('leaves out the last active day when there was no activity', async () => {
    api({ last_active_day: undefined });
    renderApp('/players/S01');
    expect(await screen.findByText(/640 € deposited\./)).toBeInTheDocument();
    expect(screen.queryByText(/Last active/)).toBeNull();
  });

  const unranked = { score: undefined, band: undefined, rank: undefined, rank_of: undefined, reasons: undefined };

  it("says the player is not in this week's queue, without chip, score, rank or caption", async () => {
    api(unranked);
    renderApp('/players/S01');
    expect(await screen.findByText("Not in this week's queue")).toBeInTheDocument();
    expect(document.querySelector('.scorebox')?.textContent).toBe("Not in this week's queue");
    expect(screen.getByText('No score for this week, so there are no reasons.')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Reasons' })).toBeInTheDocument();
    expect(screen.queryByText('Strongest first')).toBeNull();
  });

  it('does not call a low-band player flagged', async () => {
    api({ band: 'low' });
    renderApp('/players/S01');
    expect(await screen.findByRole('heading', { name: 'What the score is based on' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Why this player is flagged' })).toBeNull();
    expect(screen.getByText('Strongest first')).toBeInTheDocument();
  });

  it.each(['high', 'elevated', 'low'])('says the model gave no reasons for an empty list, %s band', async (band) => {
    api({ band, reasons: [] });
    renderApp('/players/S01');
    expect(await screen.findByText('The model gave no reasons for this score.')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Reasons' })).toBeInTheDocument();
    expect(screen.queryByText('Strongest first')).toBeNull();
    expect(screen.getByText('Fixed rules')).toBeInTheDocument();
  });

  it('shows the no-rule copy and the hint to choose a later week', async () => {
    api({ first_high_day: null, rule_flags: [] });
    renderApp('/players/S01');
    await screen.findByText(/Operator P3/);
    expect(screen.getAllByText('No fixed rule has fired before 25 Mar 2024.')).toHaveLength(1);
    expect(document.querySelector('.claim')?.textContent).toBe('Not in the high band up to 25 Mar 2024');
    expect(screen.getByText('Choose a later week to see if the model flags this player.')).toBeInTheDocument();
  });

  it('does not offer a later week on the last week', async () => {
    api({ as_of_day: 210, first_high_day: null });
    renderApp('/players/S01?week=2024-07-29');
    await screen.findByText(/Operator P3/);
    expect(document.querySelector('.claim')).toBeInTheDocument();
    expect(screen.queryByText(/Choose a later week/)).toBeNull();
  });

  it('asks both endpoints for the replay day and follows it', async () => {
    const mock = api();
    const { router } = renderApp('/players/S01?week=2024-03-25');
    await screen.findByText(/Operator P3/);
    expect(urls(mock).filter((u) => u.includes('as_of_day=84') && u.includes('/players/S01'))).toHaveLength(2);
    await act(() => router.navigate('/players/S01?week=2024-03-18'));
    await waitFor(() => expect(urls(mock).filter((u) => u.includes('as_of_day=77'))).toHaveLength(2));
  });

  it('says there is no history before the week on 404', async () => {
    api({}, { '/api/v1/players/S01': { status: 404, body: { code: 'not_found', message: 'x' } } });
    renderApp('/players/S01');
    expect(await screen.findByText('No history for player S01 before 25 Mar 2024.')).toBeInTheDocument();
    expect(document.querySelector('.crumb a')).toHaveTextContent('Review queue');
    expect(screen.queryByText(/not in this dataset/)).toBeNull();
    expect(document.querySelector('svg[role=img]')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Save review' })).toBeNull();
  });

  it('says it cannot load on a server error', async () => {
    api({}, { '/api/v1/players/S01': { status: 500, body: { code: 'internal', message: 'x' } } });
    renderApp('/players/S01?week=2024-03-25');
    expect(await screen.findByText("Can't load this case.")).toBeInTheDocument();
  });

  it('never shows data of another day or player while loading', async () => {
    let hang = false;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: RequestInfo | URL) => {
        const u = new URL(String(input), 'http://localhost');
        if (hang && u.pathname.startsWith('/api/v1/players/')) return new Promise<Response>(() => {});
        const body = u.pathname.endsWith('/timeline')
          ? timelineBody
          : u.pathname === '/api/v1/replay'
            ? replayBody
            : { ...playerBody, as_of_day: 98 };
        return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
      }),
    );
    const { router } = renderApp('/players/S01?week=2024-04-08');
    expect(await screen.findByText(/before 8 Apr 2024, 640/)).toBeInTheDocument();
    hang = true;
    await act(() => router.navigate('/players/S01?week=2024-03-11'));
    expect(await screen.findByText('Loading the case…')).toBeInTheDocument();
    expect(screen.queryByText(/before 8 Apr 2024/)).not.toBeInTheDocument();
    await act(() => router.navigate('/players/S02?week=2024-03-11'));
    expect(await screen.findByRole('heading', { name: 'Player S02' })).toBeInTheDocument();
    expect(screen.queryByText(/Operator P3/)).not.toBeInTheDocument();
  });

  it('keeps the cached case with an alert when a refetch fails', async () => {
    const mock = api();
    const { router } = renderApp('/players/S01?week=2024-03-25');
    await screen.findByText(/before 25 Mar 2024, 640/);
    await act(() => router.navigate('/players/S01?week=2024-03-18'));
    await waitFor(() => expect(urls(mock).filter((u) => u.includes('as_of_day=77'))).toHaveLength(2));
    mock.mockImplementation(async (input: RequestInfo | URL) => {
      const u = new URL(String(input), 'http://localhost');
      return u.pathname.startsWith('/api/v1/players/')
        ? new Response('{}', { status: 500 })
        : new Response(JSON.stringify(replayBody), { status: 200 });
    });
    await act(() => router.navigate('/players/S01?week=2024-03-25'));
    expect(await screen.findByText("Can't refresh this case. Showing the last loaded week.")).toHaveAttribute(
      'role',
      'alert',
    );
    expect(screen.getByText(/Operator P3/)).toBeInTheDocument();
  });

  it('keeps the last loaded day with an alert when a new day fails to load', async () => {
    const mock = api();
    const { router } = renderApp('/players/S01?week=2024-03-25');
    await screen.findByText(/before 25 Mar 2024, 640/);
    mock.mockImplementation(async (input: RequestInfo | URL) => {
      const u = new URL(String(input), 'http://localhost');
      if (u.pathname === '/api/v1/replay') return new Response(JSON.stringify(replayBody), { status: 200 });
      if (u.pathname.endsWith('/timeline')) return new Response(JSON.stringify(timelineBody), { status: 200 });
      return new Response('{}', { status: 500 });
    });
    await act(() => router.navigate('/players/S01?week=2024-04-01'));
    expect(await screen.findByText("Can't refresh this case. Showing the last loaded week.")).toHaveAttribute(
      'role',
      'alert',
    );
    expect(screen.getByRole('heading', { name: 'Player S01' })).toBeInTheDocument();
    expect(screen.getByText(/before 25 Mar 2024, 640/)).toBeInTheDocument();
    expect(screen.queryByText("Can't load this case.")).not.toBeInTheDocument();
  });

  it('saves a review with the day of the case shown, not the requested day', async () => {
    const mock = api();
    const { router } = renderApp('/players/S01?week=2024-03-25');
    await screen.findByText(/before 25 Mar 2024, 640/);
    mock.mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) => {
      const u = new URL(String(input), 'http://localhost');
      if (u.pathname === '/api/v1/replay') return new Response(JSON.stringify(replayBody), { status: 200 });
      if (u.pathname.endsWith('/timeline')) return new Response(JSON.stringify(timelineBody), { status: 200 });
      if (u.pathname.endsWith('/reviews')) {
        return init?.method === 'POST'
          ? new Response(
              JSON.stringify({
                id: 1,
                player_id: 'S01',
                reviewer: 'a@b.co',
                blind: false,
                model_version: 'v',
                created_at: '2026-01-01T00:00:00Z',
                ...JSON.parse(String(init.body)),
              }),
              { status: 201 },
            )
          : new Response(JSON.stringify({ items: [] }), { status: 200 });
      }
      return new Response('{}', { status: 500 });
    });
    await act(() => router.navigate('/players/S01?week=2024-04-01'));
    await screen.findByText("Can't refresh this case. Showing the last loaded week.");
    fireEvent.click(screen.getByLabelText(/No concern/));
    fireEvent.click(screen.getByRole('button', { name: 'Save review' }));
    const calls = () => mock.mock.calls as unknown as [RequestInfo | URL, RequestInit?][];
    await waitFor(() => expect(calls().some((c) => c[1]?.method === 'POST')).toBe(true));
    const post = calls().find((c) => c[1]?.method === 'POST');
    expect(JSON.parse(String(post?.[1]?.body)).as_of_day).toBe(84);
  });

  it('puts the timeline legend in the panel header', async () => {
    api();
    renderApp('/players/S01?week=2024-03-25');
    await screen.findByText(/Operator P3/);
    expect(document.querySelector('.panel-h .tl-legend')).toBeInTheDocument();
  });

  it('shows the chart only once the timeline day matches the case day', async () => {
    let hang = false;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: RequestInfo | URL) => {
        const u = new URL(String(input), 'http://localhost');
        const d = Number(u.searchParams.get('as_of_day'));
        if (u.pathname === '/api/v1/replay') return Promise.resolve(new Response(JSON.stringify(replayBody)));
        if (u.pathname.endsWith('/timeline'))
          return Promise.resolve(new Response(JSON.stringify({ ...timelineBody, as_of_day: d })));
        if (hang) return new Promise<Response>(() => {});
        return Promise.resolve(new Response(JSON.stringify({ ...playerBody, as_of_day: d })));
      }),
    );
    const { router } = renderApp('/players/S01?week=2024-03-25');
    expect(await screen.findByText(/before 25 Mar 2024, 640/)).toBeInTheDocument();
    await waitFor(() => expect(document.querySelector('svg[role=img]')).toBeInTheDocument());
    hang = true;
    await act(() => router.navigate('/players/S01?week=2024-04-01'));
    await waitFor(() => expect(document.querySelector('svg[role=img]')).not.toBeInTheDocument());
    expect(screen.getByText(/before 25 Mar 2024, 640/)).toBeInTheDocument();
  });

  it('alerts about the timeline alone and keeps the rest of the case', async () => {
    api({}, { '/api/v1/players/S01/timeline': { status: 500, body: { code: 'internal', message: 'x' } } });
    renderApp('/players/S01?week=2024-03-25');
    expect(await screen.findByText("Can't load the timeline.")).toHaveAttribute('role', 'alert');
    expect(screen.getByText(/Operator P3/)).toBeInTheDocument();
    expect(screen.getByText('Deposited during losing sessions')).toBeInTheDocument();
    expect(screen.queryByText(/Can't refresh this case/)).not.toBeInTheDocument();
    expect(document.querySelector('svg[role=img]')).not.toBeInTheDocument();
  });

  it('links the crumb back to the queue with its filters at the current day', async () => {
    api();
    const { router } = renderApp('/');
    await act(() =>
      router.navigate('/players/S01?week=2024-03-25', { state: { queueSearch: '?band=high&week=2024-03-04' } }),
    );
    expect(await screen.findByRole('link', { name: 'Review queue', current: false })).toHaveAttribute(
      'href',
      '/?band=high&week=2024-03-25',
    );
  });

  it('links the crumb to the plain queue without state', async () => {
    api();
    renderApp('/players/S01?week=2024-03-25');
    await screen.findByText(/Operator P3/);
    expect(document.querySelector('.crumb a')).toHaveAttribute('href', '/?week=2024-03-25');
  });

  it('encodes odd ids and shows them in the crumb', async () => {
    const mock = mockApi({
      '/api/v1/replay': { status: 200, body: replayBody },
      '/api/v1/players/a%2Fb%20c': { status: 200, body: { ...playerBody, player_id: 'a/b c' } },
      '/api/v1/players/a%2Fb%20c/timeline': { status: 200, body: timelineBody },
    });
    renderApp('/players/a%2Fb%20c?week=2024-03-25');
    await screen.findByText(/Operator P3/);
    expect(urls(mock)).toContain('/api/v1/players/a%2Fb%20c?as_of_day=84');
    expect(document.querySelector('.crumb')).toHaveTextContent('Review queue / a/b c');
  });
});
