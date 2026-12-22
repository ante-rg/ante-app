import { act, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { mockApi, renderApp, replayBody } from '../test/render';

const body = {
  as_of_day: 84,
  items: [
    {
      operator_code: 'P1',
      players: 20,
      high: 2,
      elevated: 3,
      low: 14,
      flagged_by_rules_too: 4,
      reviewed: 5,
    },
    {
      operator_code: 'P2',
      players: 20,
      high: 0,
      elevated: 1,
      low: 19,
      flagged_by_rules_too: 0,
      reviewed: 0,
    },
  ],
};

const api = (q: { status: number; body: unknown } = { status: 200, body }) =>
  mockApi({ '/api/v1/replay': { status: 200, body: replayBody }, '/api/v1/operators': q });

const urls = (mock: ReturnType<typeof api>) =>
  mock.mock.calls.map((c) => String(c[0])).filter((u) => u.startsWith('/api/v1/operators'));

describe('OperatorsScreen', () => {
  it('renders one row per operator with its numbers', async () => {
    api();
    renderApp('/operators');
    const p1 = (await screen.findByRole('link', { name: 'P1' })).closest('tr') as HTMLElement;
    const heads = screen.getAllByRole('columnheader').map((h) => h.textContent);
    expect(heads).toEqual([
      'Operator',
      'In the queue',
      'Bands',
      'High',
      'Elevated',
      'Low',
      'Also flagged by rules',
      'Reviewed',
    ]);
    const cells = within(p1)
      .getAllByRole('cell')
      .map((c) => c.textContent);
    expect([cells[1], ...cells.slice(3)]).toEqual(['20', '2', '3', '14', '4', '5']);
    expect(screen.getAllByRole('row')).toHaveLength(3);
  });

  it('links the operator to the queue, keeping the week', async () => {
    api();
    renderApp('/operators');
    expect(await screen.findByRole('link', { name: 'P1' })).toHaveAttribute('href', '/?operator=P1&week=2024-03-25');
  });

  it('keeps blind mode in the link', async () => {
    api();
    renderApp('/operators?mode=blind');
    expect(await screen.findByRole('link', { name: 'P1' })).toHaveAttribute(
      'href',
      '/?operator=P1&week=2024-03-25&mode=blind',
    );
  });

  it('introduces the queue of the week', async () => {
    api();
    renderApp('/operators');
    expect(
      await screen.findByText(
        'Queue for 25 Mar 2024. Each operator is ranked on its own: high is the top 5% of its queue, elevated is the rest of the top 20%. A score of 0 is always low.',
      ),
    ).toBeInTheDocument();
  });

  it('draws no squares for an empty week', async () => {
    api({
      status: 200,
      body: { as_of_day: 84, items: [{ ...body.items[0], players: 0, high: 0, elevated: 0, low: 0 }] },
    });
    renderApp('/operators');
    await screen.findByRole('link', { name: 'P1' });
    expect(document.querySelectorAll('.pop i')).toHaveLength(0);
    expect(document.body.textContent).not.toContain('NaN');
  });

  it('draws the band strip', async () => {
    api();
    renderApp('/operators');
    expect(await screen.findByRole('img', { name: '2 high, 3 elevated, 14 low' })).toBeInTheDocument();
  });

  it('requests with the week and again when it changes', async () => {
    const mock = api();
    const { router } = renderApp('/operators');
    await waitFor(() => expect(urls(mock).some((u) => u.includes('as_of_day=84'))).toBe(true));
    await act(() => router.navigate('/operators?week=2024-04-01'));
    await waitFor(() => expect(urls(mock).some((u) => u.includes('as_of_day=91'))).toBe(true));
  });

  it('shows an error when the first load fails', async () => {
    api({ status: 500, body: { code: 'internal', message: 'x' } });
    renderApp('/operators');
    expect(await screen.findByRole('alert')).toHaveTextContent("Can't load operators.");
  });

  it('says so when there are no operators', async () => {
    api({ status: 200, body: { as_of_day: 7, items: [] } });
    renderApp('/operators');
    expect(await screen.findByText('No operators in this dataset.')).toBeInTheDocument();
  });

  const pendingAt = (pendingDay: string) =>
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const u = new URL(String(input), 'http://localhost');
        if (u.pathname === '/api/v1/replay') return new Response(JSON.stringify(replayBody));
        if (u.searchParams.get('as_of_day') === pendingDay) return new Promise<Response>(() => {});
        return new Response(JSON.stringify(body));
      }),
    );

  it('does not show later-week rows under an earlier week', async () => {
    pendingAt('84');
    const { router } = renderApp('/operators?week=2024-04-01');
    await screen.findByRole('link', { name: 'P1' });
    await act(() => router.navigate('/operators?week=2024-03-25'));
    await waitFor(() => expect(screen.queryByRole('link', { name: 'P1' })).toBeNull());
    expect(screen.getByText('Loading operators…')).toBeInTheDocument();
  });

  it('keeps earlier-week rows while a later week loads', async () => {
    pendingAt('91');
    const { router } = renderApp('/operators');
    await screen.findByRole('link', { name: 'P1' });
    await act(() => router.navigate('/operators?week=2024-04-01'));
    expect(screen.getByRole('link', { name: 'P1' })).toBeInTheDocument();
    expect(screen.getByText(/Each operator is ranked/)).toHaveTextContent('Queue for 25 Mar 2024.');
  });
});
