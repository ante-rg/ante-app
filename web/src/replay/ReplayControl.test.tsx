import { act, fireEvent, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mockApi, renderApp, replayBody } from '../test/render';

const ok = { '/api/v1/replay': { status: 200, body: replayBody } };

const dateField = () => screen.getByLabelText('Queue for Monday');
const button = (name: string) => screen.getByRole('button', { name });
const type = (value: string) => fireEvent.change(dateField(), { target: { value } });

async function start(url: string) {
  mockApi(ok);
  const { router } = renderApp(url);
  await screen.findByRole('button', { name: 'Play' });
  vi.useFakeTimers();
  return { router };
}

describe('ReplayControl', () => {
  afterEach(() => vi.useRealTimers());

  it('is a date input limited to the Mondays of the replay', async () => {
    await start('/');
    expect(dateField()).toHaveAttribute('type', 'date');
    expect(dateField()).toHaveAttribute('min', '2024-01-08');
    expect(dateField()).toHaveAttribute('max', '2024-07-29');
    expect(dateField()).toHaveAttribute('step', '7');
    expect(dateField()).toHaveValue('2024-03-25');
  });

  it('moves a week back and forward', async () => {
    await start('/');
    fireEvent.click(button('Previous week'));
    expect(dateField()).toHaveValue('2024-03-18');
    fireEvent.click(button('Next week'));
    expect(dateField()).toHaveValue('2024-03-25');
  });

  it.each([
    ['2024-01-08', 'Previous week', 'Next week'],
    ['2024-07-29', 'Next week', 'Previous week'],
  ])('at %s disables %s only', async (week, off, on) => {
    await start(`/?week=${week}`);
    expect(button(off)).toHaveAttribute('aria-disabled', 'true');
    expect(button(on)).toHaveAttribute('aria-disabled', 'false');
  });

  it('keeps focus on Next week when it reaches the last week', async () => {
    await start('/?week=2024-07-22');
    button('Next week').focus();
    fireEvent.click(button('Next week'));
    expect(button('Next week')).toHaveAttribute('aria-disabled', 'true');
    fireEvent.click(button('Next week'));
    expect(dateField()).toHaveValue('2024-07-29');
    expect(button('Next week')).toHaveFocus();
  });

  it('plays one week per 400 ms and stops at the last week', async () => {
    await start('/?week=2024-07-15');
    fireEvent.click(button('Play'));
    expect(button('Pause')).toHaveAttribute('aria-pressed', 'true');
    await act(() => vi.advanceTimersByTimeAsync(400));
    expect(dateField()).toHaveValue('2024-07-22');
    await act(() => vi.advanceTimersByTimeAsync(400));
    expect(dateField()).toHaveValue('2024-07-29');
    expect(button('Play')).toBeInTheDocument();
  });

  it('restarts from the first week when pressed at the last', async () => {
    await start('/?week=2024-07-29');
    fireEvent.click(button('Play'));
    expect(dateField()).toHaveValue('2024-01-08');
    expect(button('Pause')).toBeInTheDocument();
  });

  it('commits a chosen Monday at once', async () => {
    const { router } = await start('/');
    type('2024-03-18');
    expect(router.state.location.search).toBe('?week=2024-03-18');
  });

  it.each(['0002-03-18', '2024-03-20', '2030-01-07'])('waits before moving to %s', async (value) => {
    const { router } = await start('/');
    type(value);
    expect(router.state.location.search).toBe('');
    expect(dateField()).toHaveValue(value);
  });

  it.each([
    ['Enter', () => fireEvent.keyDown(dateField(), { key: 'Enter' })],
    ['blur', () => fireEvent.blur(dateField())],
  ])('moves to the Monday of a typed Wednesday on %s', async (_name, commit) => {
    const { router } = await start('/');
    type('2024-03-20');
    commit();
    expect(router.state.location.search).toBe('?week=2024-03-18');
    expect(dateField()).toHaveValue('2024-03-18');
  });

  const press = (key: string, altKey = false) => fireEvent.keyDown(dateField(), { key, altKey });

  it.each(['6', 'ArrowUp', 'ArrowDown', 'Backspace', 'Delete'])('holds a Monday typed with %s', async (key) => {
    const { router } = await start('/');
    press(key);
    type('2024-04-01');
    expect(router.state.location.search).toBe('');
    fireEvent.blur(dateField());
    expect(router.state.location.search).toBe('?week=2024-04-01');
  });

  it('commits a typed Monday on Enter', async () => {
    const { router } = await start('/');
    press('1');
    type('2024-04-01');
    press('Enter');
    expect(router.state.location.search).toBe('?week=2024-04-01');
  });

  it.each([
    ['a pointer press', () => fireEvent.pointerDown(dateField())],
    ['Space', () => press(' ')],
    ['Alt+ArrowDown', () => press('ArrowDown', true)],
    ['blur', () => fireEvent.blur(dateField())],
  ])('commits a pick at once after %s', async (_name, open) => {
    const { router } = await start('/');
    press('1');
    open();
    type('2024-03-18');
    expect(router.state.location.search).toBe('?week=2024-03-18');
  });

  it('never writes the old week back into the input after a pick', async () => {
    await start('/');
    const input = dateField() as HTMLInputElement;
    const own = Object.getOwnPropertyDescriptor(input, 'value') as Required<PropertyDescriptor>;
    const writes: string[] = [];
    Object.defineProperty(input, 'value', {
      ...own,
      set(v: string) {
        writes.push(v);
        own.set.call(this, v);
      },
    });
    type('2024-03-18');
    expect(input).toHaveValue('2024-03-18');
    expect(writes).not.toContain('2024-03-25');
  });

  it('drops an open draft when the week changes from outside', async () => {
    const { router } = await start('/');
    type('2024-03-20');
    await act(() => router.navigate('/?week=2024-04-08'));
    expect(dateField()).toHaveValue('2024-04-08');
    fireEvent.blur(dateField());
    expect(router.state.location.search).toBe('?week=2024-04-08');
  });

  it.each(['0002-03-18', '2030-01-07', '2024-01-07'])('drops %s on blur', async (value) => {
    const { router } = await start('/');
    type(value);
    fireEvent.blur(dateField());
    expect(router.state.location.search).toBe('');
    expect(dateField()).toHaveValue('2024-03-25');
  });

  it('moves a date just after the last Monday to it', async () => {
    const { router } = await start('/');
    type('2024-07-31');
    press('Enter');
    expect(router.state.location.search).toBe('?week=2024-07-29');
  });

  it('drops the draft on Escape', async () => {
    const { router } = await start('/');
    type('2024-03-20');
    fireEvent.keyDown(dateField(), { key: 'Escape' });
    expect(dateField()).toHaveValue('2024-03-25');
    fireEvent.blur(dateField());
    expect(router.state.location.search).toBe('');
  });
});
