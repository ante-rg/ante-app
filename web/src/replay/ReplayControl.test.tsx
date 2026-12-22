import { act, fireEvent, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mockApi, renderApp, replayBody } from '../test/render';

const ok = { '/api/v1/replay': { status: 200, body: replayBody } };

const dayField = () => screen.getByRole('textbox', { name: 'Go to day' });

async function start(url: string) {
  mockApi(ok);
  const { router } = renderApp(url);
  const play = await screen.findByRole('button', { name: 'Play' });
  vi.useFakeTimers();
  return { router, play };
}

describe('ReplayControl', () => {
  afterEach(() => vi.useRealTimers());

  it('plays one day per 400 ms and stops at max_day', async () => {
    const { play } = await start('/?day=28');
    fireEvent.click(play);
    expect(screen.getByRole('button', { name: 'Pause' })).toHaveAttribute('aria-pressed', 'true');
    await act(() => vi.advanceTimersByTimeAsync(400));
    expect(dayField()).toHaveValue('29');
    await act(() => vi.advanceTimersByTimeAsync(400));
    expect(dayField()).toHaveValue('30');
    expect(screen.getByRole('button', { name: 'Play' })).toBeInTheDocument();
  });

  it('restarts from 0 when pressed at max_day', async () => {
    const { play } = await start('/?day=30');
    fireEvent.click(play);
    expect(dayField()).toHaveValue('0');
    expect(screen.getByRole('button', { name: 'Pause' })).toBeInTheDocument();
  });

  it('goes to a typed day only on Enter or blur, clamped to max_day', async () => {
    const { router } = await start('/?day=12');
    fireEvent.change(dayField(), { target: { value: '7' } });
    expect(router.state.location.search).toBe('?day=12');
    fireEvent.keyDown(dayField(), { key: 'Enter' });
    expect(router.state.location.search).toBe('?day=7');
    fireEvent.change(dayField(), { target: { value: '999' } });
    fireEvent.blur(dayField());
    expect(router.state.location.search).toBe('?day=30');
    expect(dayField()).toHaveValue('30');
  });

  it('drops a typed value that is not a day, and on Escape', async () => {
    const { router } = await start('/?day=12');
    fireEvent.change(dayField(), { target: { value: 'x' } });
    fireEvent.keyDown(dayField(), { key: 'Enter' });
    expect(dayField()).toHaveValue('12');
    fireEvent.change(dayField(), { target: { value: '5' } });
    fireEvent.keyDown(dayField(), { key: 'Escape' });
    fireEvent.blur(dayField());
    expect(router.state.location.search).toBe('?day=12');
  });
});
