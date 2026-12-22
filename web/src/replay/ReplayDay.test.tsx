import { act, fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { mockApi, renderApp, replayBody } from '../test/render';

const ok = { '/api/v1/replay': { status: 200, body: replayBody } };

describe('ReplayDayProvider', () => {
  const dateField = () => screen.findByLabelText('Queue for Monday');

  const next = () => fireEvent.click(screen.getByRole('button', { name: 'Next week' }));

  it('uses default_day and leaves the URL alone when there is no week', async () => {
    mockApi(ok);
    const { router } = renderApp('/');
    expect(await dateField()).toHaveValue('2024-03-25');
    expect(router.state.location.search).toBe('');
  });

  it('takes the week from the URL', async () => {
    mockApi(ok);
    renderApp('/?week=2024-03-18');
    expect(await dateField()).toHaveValue('2024-03-18');
  });

  it.each([
    ['2024-03-20', '2024-03-18'],
    ['2030-01-07', '2024-07-29'],
    ['2000-01-03', '2024-01-08'],
    ['abc', '2024-03-25'],
  ])('shows and replaces week=%s with %s', async (asked, shown) => {
    mockApi(ok);
    const { router } = renderApp(`/?week=${asked}`);
    expect(await dateField()).toHaveValue(shown);
    expect(router.state.location.search).toBe(`?week=${shown}`);
    expect(router.state.historyAction).toBe('REPLACE');
  });

  it('ignores an old day param, and setDay removes it', async () => {
    mockApi(ok);
    const { router } = renderApp('/?day=120');
    expect(await dateField()).toHaveValue('2024-03-25');
    expect(router.state.location.search).toBe('?day=120');
    next();
    expect(router.state.location.search).toBe('?week=2024-04-01');
  });

  it('setDay keeps the other params', async () => {
    mockApi(ok);
    const { router } = renderApp('/?week=2024-03-18&band=high');
    await dateField();
    next();
    expect(router.state.location.search).toBe('?week=2024-03-25&band=high');
  });

  it('setDay keeps the router state', async () => {
    mockApi(ok);
    const { router } = renderApp('/');
    await dateField();
    await act(() => router.navigate('/players/S01?week=2024-03-18', { state: { queueSearch: '?band=high' } }));
    next();
    expect(router.state.location.search).toBe('?week=2024-03-25');
    expect(router.state.location.state).toEqual({ queueSearch: '?band=high' });
  });

  it.each(['no_ranks', 'no_active_model'])('says no model is loaded on 404 %s', async (code) => {
    mockApi({ '/api/v1/replay': { status: 404, body: { code, message: 'x' } } });
    renderApp('/');
    expect(await screen.findByText(/No model is loaded\. Load artifacts with/)).toBeInTheDocument();
  });

  it('says the API is unreachable on 500', async () => {
    mockApi({ '/api/v1/replay': { status: 500, body: { code: 'internal', message: 'x' } } });
    renderApp('/');
    expect(await screen.findByText("Can't reach the API")).toBeInTheDocument();
  });

  it('renders /health when no model is loaded', async () => {
    mockApi({
      '/api/v1/replay': { status: 404, body: { code: 'no_ranks', message: 'x' } },
      '/healthz': { status: 200, body: { status: 'ok', version: 'abc' } },
    });
    renderApp('/health');
    expect(await screen.findByText('API status: ok')).toBeInTheDocument();
  });

  it('keeps the week on nav links and marks the queue current on a player route', async () => {
    mockApi(ok);
    renderApp('/players/S01?week=2024-03-18');
    await dateField();
    const link = screen.getByRole('link', { name: 'Review queue', current: 'page' });
    expect(link).toHaveAttribute('href', '/?week=2024-03-18');
  });

  it('keeps the mark and nav, and puts the message in main, when no model is loaded', async () => {
    mockApi({ '/api/v1/replay': { status: 404, body: { code: 'no_ranks', message: 'x' } } });
    renderApp('/');
    const msg = await screen.findByText(/No model is loaded/);
    expect(within(screen.getByRole('main')).getByText(/No model is loaded/)).toBe(msg);
    expect(screen.getByText('Ante')).toBeVisible();
    expect(screen.getByRole('link', { name: 'Review queue' })).toHaveAttribute('href', '/');
    expect(screen.queryByLabelText('Queue for Monday')).not.toBeInTheDocument();
  });

  it('shows the mark and the loading text in main while loading', () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise(() => {})),
    );
    renderApp('/');
    expect(screen.getByText('Ante')).toBeVisible();
    expect(within(screen.getByRole('main')).getByText('Loading the replay…')).toBeInTheDocument();
  });
});
