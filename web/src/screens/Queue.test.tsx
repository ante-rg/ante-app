import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { mockApi, renderApp, replayBody } from '../test/render';

const trend = Array.from({ length: 12 }, (_, i) => 0.5 + i / 100);
const item = {
  days_observed: 70,
  last_active_day: 83,
  score_trend: trend,
  review_status: 'pending',
};
const queueBody = {
  as_of_day: 84,
  mode: 'normal',
  counts: { high: 2, elevated: 2, low: 183, pending_review: 4, new_high_since_previous_week: 3 },
  meta: replayBody.meta,
  items: [
    {
      ...item,
      player_id: 'S01',
      operator_code: 'P1',
      rank: 3,
      rank_of: 412,
      score: 0.91,
      band: 'high',
      main_reason: 'R1',
      flagged_by_rules: true,
    },
    {
      ...item,
      player_id: 'S02',
      operator_code: 'P2',
      rank: 2,
      rank_of: 40,
      score: 0.8,
      band: 'elevated',
      main_reason: 'R2',
      flagged_by_rules: false,
    },
    {
      player_id: 'S20',
      operator_code: 'P3',
      days_observed: 70,
      rank: 40,
      rank_of: 40,
      score: 0.1,
      band: 'low',
      score_trend: Array(12).fill(null),
      main_reason: 'R3',
      flagged_by_rules: false,
      review_status: 'pending',
    },
  ],
};

const blindBody = {
  as_of_day: 84,
  mode: 'blind',
  counts: {},
  meta: replayBody.meta,
  items: [
    {
      player_id: 'S02',
      operator_code: 'P2',
      as_of_day: 91,
      days_observed: 70,
      last_active_day: 83,
      review_status: 'pending',
    },
    {
      player_id: 'S01',
      operator_code: 'P1',
      as_of_day: 77,
      days_observed: 70,
      review_status: 'reviewed',
      last_outcome: 'not_enough_data',
    },
  ],
};

const api = (q: { status: number; body: unknown } = { status: 200, body: queueBody }) =>
  mockApi({ '/api/v1/replay': { status: 200, body: replayBody }, '/api/v1/queue': q });

const queueUrls = (mock: ReturnType<typeof api>) =>
  mock.mock.calls.map((c) => String(c[0])).filter((u) => u.startsWith('/api/v1/queue'));

const rowOf = (name: string) => screen.getByRole('row', { name });

describe('QueueScreen', () => {
  it('renders rows from the API', async () => {
    api();
    renderApp('/');
    const r1 = await screen.findByRole('row', { name: 'Open case S01' });
    const rows = screen.getAllByRole('row').slice(1);
    expect(rows.map((r) => r.getAttribute('aria-label'))).toEqual(['Open case S01', 'Open case S02', 'Open case S20']);
    expect(r1.querySelectorAll('td')[0]).toHaveTextContent(/^3 of 412$/);
    expect(r1).toHaveTextContent('High');
    expect(r1).toHaveTextContent('0.91');
    expect(r1).toHaveTextContent('R1');
    expect(r1).toHaveTextContent('Also flagged');
    expect(r1.querySelectorAll('td')[8]).toHaveTextContent(/^24 Mar 2024$/);
    const s20 = rowOf('Open case S20');
    expect(s20.querySelectorAll('td')[8]).toHaveTextContent(/^$/);
    expect(s20.querySelector('svg')).toBeNull();
    for (const r of rows) expect(r).toHaveTextContent('To review');
    const heads = screen.getAllByRole('columnheader').map((h) => h.textContent);
    expect(heads).toContain('Last 12 weeks');
    expect(heads).toContain('Last active');
  });

  it('shows head and population', async () => {
    api();
    renderApp('/');
    expect(
      await screen.findByText(
        '187 players from 5 operators in the queue for 25 Mar 2024. Each operator has its own queue. The score is a relative priority for human review, not a diagnosis.',
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'All 187 players in the queue by band, all operators' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('img', { name: '2 high, 2 elevated, 183 low' })).toBeInTheDocument();
    expect(screen.getByText(/entered high since/)).toHaveTextContent('3 entered high since 18 Mar 2024');
  });

  it('requests with the week', async () => {
    const mock = api();
    const { router } = renderApp('/');
    await waitFor(() => expect(queueUrls(mock)[0]).toBe('/api/v1/queue?as_of_day=84&band=high'));
    await router.navigate('/?week=2024-04-01');
    await waitFor(() => expect(queueUrls(mock).some((u) => u.includes('as_of_day=91'))).toBe(true));
  });

  it('filters by band and keeps the week', async () => {
    const mock = api();
    const { router } = renderApp('/?week=2024-03-25');
    await screen.findByRole('row', { name: 'Open case S01' });
    expect(screen.getByRole('button', { name: 'High' })).toHaveAttribute('aria-pressed', 'true');
    fireEvent.click(screen.getByRole('button', { name: 'High and elevated' }));
    expect(router.state.location.search).toBe('?week=2024-03-25&band=high%2Celevated');
    await waitFor(() => expect(queueUrls(mock).some((u) => u.includes('band=high%2Celevated'))).toBe(true));
    fireEvent.click(screen.getByRole('button', { name: 'High' }));
    expect(router.state.location.search).toBe('?week=2024-03-25');
  });

  it('filters by operator', async () => {
    const mock = api();
    const { router } = renderApp('/?week=2024-03-25');
    await screen.findByRole('row', { name: 'Open case S01' });
    fireEvent.change(screen.getByLabelText('Operator'), { target: { value: 'P3' } });
    expect(router.state.location.search).toBe('?week=2024-03-25&operator=P3');
    await waitFor(() => expect(queueUrls(mock).some((u) => u.includes('operator=P3'))).toBe(true));
  });

  it('applies filters from a shared link to the first request', async () => {
    const mock = api();
    renderApp('/?operator=P3&band=high,elevated');
    await screen.findByRole('row', { name: 'Open case S01' });
    expect(queueUrls(mock)[0]).toBe('/api/v1/queue?as_of_day=84&operator=P3&band=high%2Celevated');
    expect(screen.getByLabelText('Operator')).toHaveValue('P3');
    expect(screen.getByRole('button', { name: 'High and elevated' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('shows the last outcome in the Review cell', async () => {
    const items = [
      { ...queueBody.items[0], review_status: 'reviewed', last_outcome: 'not_enough_data' },
      { ...queueBody.items[1], last_outcome: null },
    ];
    api({ status: 200, body: { ...queueBody, items } });
    renderApp('/?week=2024-03-25');
    expect(await screen.findByRole('row', { name: 'Open case S01' })).toHaveTextContent('Not enough data');
    expect(rowOf('Open case S02')).toHaveTextContent('To review');
  });

  it('filters by review status and keeps the other params', async () => {
    const mock = api();
    const { router } = renderApp('/?week=2024-03-25');
    await screen.findByRole('row', { name: 'Open case S01' });
    const pressed = (n: string) => screen.getByRole('button', { name: n }).getAttribute('aria-pressed');
    expect(screen.getByRole('group', { name: 'Review status' })).toBeInTheDocument();
    expect(pressed('All')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'To review' }));
    expect(router.state.location.search).toBe('?week=2024-03-25&review=pending');
    await waitFor(() => expect(queueUrls(mock).some((u) => u.includes('review_status=pending'))).toBe(true));
    fireEvent.click(screen.getByRole('button', { name: 'Reviewed' }));
    expect(router.state.location.search).toBe('?week=2024-03-25&review=reviewed');
    await waitFor(() => expect(queueUrls(mock).some((u) => u.includes('review_status=reviewed'))).toBe(true));
    fireEvent.click(screen.getByRole('button', { name: 'All' }));
    expect(router.state.location.search).toBe('?week=2024-03-25');
    expect(queueUrls(mock).at(-1)).not.toContain('review_status');
  });

  it('reads review status from the URL', async () => {
    const mock = api();
    renderApp('/?week=2024-03-25&review=reviewed');
    await screen.findByRole('row', { name: 'Open case S01' });
    expect(queueUrls(mock)[0]).toContain('review_status=reviewed');
    expect(screen.getByRole('button', { name: 'Reviewed' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('treats an unknown review param as All', async () => {
    const mock = api();
    renderApp('/?week=2024-03-25&review=x');
    await screen.findByRole('row', { name: 'Open case S01' });
    expect(queueUrls(mock)[0]).not.toContain('review_status');
    expect(screen.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('keeps the rows when a background refetch fails', async () => {
    let queueCalls = 0;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const u = new URL(String(input), 'http://localhost');
        if (u.pathname === '/api/v1/replay') return new Response(JSON.stringify(replayBody));
        queueCalls += 1;
        return queueCalls < 3
          ? new Response(JSON.stringify(queueBody))
          : new Response(JSON.stringify({ code: 'internal', message: 'x' }), { status: 500 });
      }),
    );
    const { router } = renderApp('/?week=2024-03-25');
    await screen.findByRole('row', { name: 'Open case S01' });
    await router.navigate('/?week=2024-04-01');
    await waitFor(() => expect(queueCalls).toBe(2));
    await router.navigate('/?week=2024-03-25');
    await waitFor(() => expect(queueCalls).toBe(3));
    expect(await screen.findByRole('alert')).toHaveTextContent("Can't refresh the queue");
    expect(screen.getByRole('row', { name: 'Open case S01' })).toBeInTheDocument();
  });

  it('keeps the dates of the loaded week while a later week loads', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const u = new URL(String(input), 'http://localhost');
        if (u.pathname === '/api/v1/replay') return new Response(JSON.stringify(replayBody));
        if (u.searchParams.get('as_of_day') === '91') return new Promise<Response>(() => {});
        return new Response(JSON.stringify(queueBody));
      }),
    );
    const { router } = renderApp('/?week=2024-03-25');
    await screen.findByRole('row', { name: 'Open case S01' });
    await act(() => router.navigate('/?week=2024-04-01'));
    expect(screen.getByText(/187 players from 5 operators/)).toHaveTextContent('in the queue for 25 Mar 2024.');
    expect(screen.getByText(/entered high since/)).toHaveTextContent('3 entered high since 18 Mar 2024');
  });

  it('does not show later-day rows under an earlier week', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const u = new URL(String(input), 'http://localhost');
        if (u.pathname === '/api/v1/replay') return new Response(JSON.stringify(replayBody));
        if (u.searchParams.get('as_of_day') === '77') return new Promise<Response>(() => {});
        return new Response(JSON.stringify(queueBody));
      }),
    );
    const { router } = renderApp('/?week=2024-03-25');
    await screen.findByRole('row', { name: 'Open case S01' });
    await router.navigate('/?week=2024-03-18');
    await waitFor(() => expect(screen.queryByRole('row', { name: 'Open case S01' })).toBeNull());
  });

  it('ignores an unknown operator param', async () => {
    const mock = api();
    renderApp('/?week=2024-03-25&operator=zzz');
    await screen.findByRole('row', { name: 'Open case S01' });
    expect(queueUrls(mock).every((u) => !u.includes('operator='))).toBe(true);
    expect(screen.getByLabelText('Operator')).toHaveValue('');
  });

  it('has no show top field and sends no capacity', async () => {
    const mock = api();
    renderApp('/?capacity=3');
    await screen.findByRole('row', { name: 'Open case S01' });
    expect(screen.queryByLabelText('Show top')).toBeNull();
    expect(queueUrls(mock).some((u) => u.includes('capacity'))).toBe(false);
  });

  it('uses singular nouns for one player', async () => {
    api({
      status: 200,
      body: { ...queueBody, counts: { high: 1, elevated: 0, low: 0 }, items: [queueBody.items[0]] },
    });
    renderApp('/');
    expect(await screen.findByText('1 player shown.')).toBeInTheDocument();
    expect(screen.getByText(/1 player from 5 operators/)).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'All 1 player in the queue by band, all operators' }),
    ).toBeInTheDocument();
  });

  it('shows the footer', async () => {
    api();
    renderApp('/');
    expect(await screen.findByText('3 players shown.')).toBeInTheDocument();
  });

  it('hides the entered-high note in the first week', async () => {
    api({ status: 200, body: { ...queueBody, as_of_day: 7 } });
    renderApp('/?week=2024-01-08');
    await screen.findByRole('row', { name: 'Open case S01' });
    expect(screen.getByRole('heading', { name: /in the queue by band/ })).toBeInTheDocument();
    expect(screen.queryByText(/entered high/)).toBeNull();
  });

  it('says the week is empty and draws no squares', async () => {
    api({ status: 200, body: { ...queueBody, counts: { high: 0, elevated: 0, low: 0 }, items: [] } });
    renderApp('/');
    expect(await screen.findByText('No players in the queue for this week.')).toBeInTheDocument();
    expect(screen.queryByRole('img')).toBeNull();
    expect(document.body.textContent).not.toContain('NaN');
  });

  it('shows the empty row', async () => {
    api({ status: 200, body: { ...queueBody, items: [] } });
    renderApp('/?operator=P3');
    expect(
      await screen.findByText('No players match these filters. Choose "All operators" or another band.'),
    ).toBeInTheDocument();
  });

  it('shows the review-status empty copy when a review filter is set', async () => {
    api({ status: 200, body: { ...queueBody, items: [] } });
    renderApp('/?week=2024-03-25&review=reviewed');
    expect(
      await screen.findByText('No players match these filters. Choose "All operators" or another review status.'),
    ).toBeInTheDocument();
  });

  it('moves with j/k and opens with Enter or click', async () => {
    api();
    const { router } = renderApp('/?band=high');
    const s01 = await screen.findByRole('row', { name: 'Open case S01' });
    s01.focus();
    fireEvent.keyDown(s01, { key: 'j' });
    expect(rowOf('Open case S02')).toHaveFocus();
    fireEvent.keyDown(rowOf('Open case S02'), { key: 'k' });
    expect(s01).toHaveFocus();
    fireEvent.keyDown(s01, { key: 'Enter' });
    expect(router.state.location.pathname).toBe('/players/S01');
    expect(router.state.location.search).toBe('?week=2024-03-25');
    expect(router.state.location.state).toEqual({ queueSearch: '?band=high' });
  });

  it('ignores j/k/Enter with a modifier key', async () => {
    api();
    const { router } = renderApp('/?week=2024-03-25');
    const s01 = await screen.findByRole('row', { name: 'Open case S01' });
    s01.focus();
    fireEvent.keyDown(s01, { key: 'k', ctrlKey: true });
    fireEvent.keyDown(s01, { key: 'j', ctrlKey: true });
    fireEvent.keyDown(s01, { key: 'Enter', metaKey: true });
    expect(s01).toHaveFocus();
    expect(router.state.location.pathname).toBe('/');
  });

  it('encodes the player id in the case URL', async () => {
    const body = { ...queueBody, items: [{ ...queueBody.items[0], player_id: 'a/b c' }] };
    api({ status: 200, body });
    const { router } = renderApp('/?week=2024-03-25');
    fireEvent.click(await screen.findByRole('row', { name: 'Open case a/b c' }));
    expect(router.state.location.pathname).toBe('/players/a%2Fb%20c');
  });

  it('shows a loading row while the queue is pending', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) =>
        String(input).startsWith('/api/v1/queue')
          ? new Promise<Response>(() => {})
          : new Response(JSON.stringify(replayBody), { status: 200 }),
      ),
    );
    renderApp('/?week=2024-03-25');
    expect(await screen.findByRole('row', { name: 'Loading the queue…' })).toBeInTheDocument();
  });

  it('opens a case on click', async () => {
    api();
    const { router } = renderApp('/?week=2024-03-25');
    fireEvent.click(await screen.findByRole('row', { name: 'Open case S02' }));
    expect(router.state.location.pathname).toBe('/players/S02');
    expect(router.state.location.search).toBe('?week=2024-03-25');
  });

  it('keeps the header when the queue fails', async () => {
    api({ status: 500, body: { code: 'internal', message: 'x' } });
    renderApp('/?week=2024-03-25');
    expect(await screen.findByRole('alert')).toHaveTextContent("Can't load the queue.");
    expect(screen.getByLabelText('Queue for Monday')).toBeInTheDocument();
  });

  describe('blind review', () => {
    const blindApi = (body: unknown = blindBody) =>
      mockApi({
        '/api/v1/replay': { status: 200, body: replayBody },
        '/api/v1/queue': { status: 200, body },
      });

    it('toggles blind mode through the switch and the URL', async () => {
      const mock = api();
      const { router } = renderApp('/?week=2024-03-25');
      await screen.findByRole('row', { name: 'Open case S01' });
      const sw = screen.getByRole('switch', { name: 'Blind review' });
      expect(sw).toHaveAttribute('aria-checked', 'false');
      fireEvent.click(sw);
      expect(router.state.location.search).toBe('?week=2024-03-25&mode=blind');
      expect(sw).toHaveAttribute('aria-checked', 'true');
      await waitFor(() => expect(queueUrls(mock).some((u) => u.includes('mode=blind'))).toBe(true));
      fireEvent.click(sw);
      expect(router.state.location.search).toBe('?week=2024-03-25');
      expect(sw).toHaveAttribute('aria-checked', 'false');
    });

    it('does not show normal rows under the blind table while the blind fetch is pending', async () => {
      api();
      renderApp('/?week=2024-03-25');
      await screen.findByRole('row', { name: 'Open case S20' });
      let release: (r: Response) => void = () => {};
      vi.stubGlobal(
        'fetch',
        vi.fn(() => new Promise<Response>((res) => (release = res))),
      );
      fireEvent.click(screen.getByRole('switch', { name: 'Blind review' }));
      await waitFor(() => expect(screen.getByRole('switch', { name: 'Blind review' })).toBeChecked());
      expect(screen.queryByRole('row', { name: 'Open case S20' })).toBeNull();
      expect(screen.queryByText('R1')).toBeNull();
      release(new Response(JSON.stringify(blindBody), { status: 200 }));
      expect(await screen.findByRole('row', { name: 'Open case S02' })).toBeInTheDocument();
    });

    it('leaves the score sentence out of the blind intro', async () => {
      blindApi();
      renderApp('/?mode=blind');
      await screen.findByRole('row', { name: 'Open case S01' });
      expect(screen.getByText('The fixed review sample. Each case is judged as of its own week.')).toBeInTheDocument();
      expect(screen.queryByText(/relative priority/)).toBeNull();
    });

    it('does not send band or capacity in blind mode', async () => {
      const mock = blindApi();
      renderApp('/?week=2024-03-25&mode=blind&band=high&capacity=3');
      await screen.findByRole('row', { name: 'Open case S01' });
      const u = queueUrls(mock)[0];
      expect(u).toContain('mode=blind');
      expect(u).not.toContain('band=');
      expect(u).not.toContain('capacity=');
    });

    it('shows the note, blind columns, numbered cases and count', async () => {
      blindApi();
      renderApp('/?week=2024-03-25&mode=blind');
      await screen.findByRole('row', { name: 'Open case S01' });
      expect(screen.getByText(/Blind review shows the fixed review sample in random order/)).toBeInTheDocument();
      const heads = screen.getAllByRole('columnheader').map((h) => h.textContent);
      expect(heads).toEqual(['Case', 'Player', 'Operator', 'Week', 'Last active', 'Your review']);
      const rows = screen.getAllByRole('row').slice(1);
      expect(rows[0].querySelectorAll('td')[0]).toHaveTextContent('1');
      expect(rows[1].querySelectorAll('td')[0]).toHaveTextContent('2');
      expect(rows[0]).toHaveTextContent('24 Mar 2024');
      expect(rows.map((r) => r.querySelectorAll('td')[3].textContent)).toEqual(['1 Apr 2024', '18 Mar 2024']);
      expect(rows[1].querySelectorAll('td')[4]).toHaveTextContent(/^$/);
      expect(rows[0]).toHaveTextContent('To review');
      expect(rows[1]).toHaveTextContent('Not enough data');
      expect(screen.queryByRole('button', { name: 'High' })).toBeNull();
      expect(screen.queryByLabelText('Show top')).toBeNull();
      expect(screen.queryByRole('img')).toBeNull();
      expect(screen.getByText('2 cases in the review sample shown.')).toBeInTheDocument();
      expect(screen.getByRole('group', { name: 'Review status' })).toBeInTheDocument();
      expect(screen.getByLabelText('Operator')).toBeInTheDocument();
    });

    it('opens a case in blind mode with Enter or click, and j/k still move', async () => {
      blindApi();
      const { router } = renderApp('/?week=2024-03-25&mode=blind');
      const s02 = await screen.findByRole('row', { name: 'Open case S02' });
      s02.focus();
      fireEvent.keyDown(s02, { key: 'j' });
      expect(rowOf('Open case S01')).toHaveFocus();
      fireEvent.keyDown(rowOf('Open case S01'), { key: 'k' });
      expect(s02).toHaveFocus();
      fireEvent.keyDown(s02, { key: 'Enter' });
      expect(router.state.location.pathname).toBe('/players/S02');
      expect(router.state.location.search).toBe('?week=2024-03-25&mode=blind');
      await router.navigate('/?week=2024-03-25&mode=blind');
      fireEvent.click(await screen.findByRole('row', { name: 'Open case S01' }));
      expect(router.state.location.search).toBe('?week=2024-03-25&mode=blind');
    });

    it('shows the review-status empty copy for an empty blind list', async () => {
      blindApi({ ...blindBody, items: [] });
      renderApp('/?week=2024-03-25&mode=blind&operator=P3');
      expect(
        await screen.findByText('No players match these filters. Choose "All operators" or another review status.'),
      ).toBeInTheDocument();
    });

    it('says no sample is loaded for an empty unfiltered blind list', async () => {
      blindApi({ ...blindBody, items: [] });
      renderApp('/?week=2024-03-25&mode=blind');
      expect(await screen.findByText('No review sample to show.')).toBeInTheDocument();
    });

    it('keeps the filters copy for an empty blind list with a review filter', async () => {
      blindApi({ ...blindBody, items: [] });
      renderApp('/?week=2024-03-25&mode=blind&review=pending');
      expect(await screen.findByText(/No players match these filters/)).toBeInTheDocument();
    });
  });
});
