import { useEffect, useRef, useState } from 'react';
import { dayToIso, isoToDay } from '../format';
import { useReplayDay } from './ReplayDay';

const TICK_MS = 400;

export function ReplayControl() {
  const { day, minDay, maxDay, week, setDay, replay } = useReplayDay();
  const dayZero = replay.day_zero;
  const [playing, setPlaying] = useState(false);
  const [draft, setDraft] = useState<string | null>(null);
  const dayRef = useRef(day);
  dayRef.current = day;
  const typing = useRef(false);

  // biome-ignore lint/correctness/useExhaustiveDependencies: a new week is the trigger
  useEffect(() => setDraft(null), [week]);

  useEffect(() => {
    if (!playing) return;
    const id = setInterval(() => {
      const next = dayRef.current + 7;
      dayRef.current = next;
      setDay(next);
      if (next >= maxDay) setPlaying(false);
    }, TICK_MS);
    return () => clearInterval(id);
  }, [playing, maxDay, setDay]);

  function toggle() {
    if (!playing && day >= maxDay) setDay(minDay);
    setPlaying(!playing);
  }

  const inRange = (n: number) => n >= minDay && n <= maxDay;

  function change(value: string) {
    setDraft(value);
    const picked = isoToDay(dayZero, value);
    if (!typing.current && picked !== null && picked % 7 === 0 && inRange(picked)) setDay(picked);
  }

  function commitDraft() {
    const typed = draft === null ? null : isoToDay(dayZero, draft);
    const monday = typed === null ? null : Math.floor(typed / 7) * 7;
    if (monday === null || !inRange(monday)) return setDraft(null);
    setDraft(dayToIso(dayZero, monday));
    setDay(monday);
  }

  return (
    <div className="replay">
      <label htmlFor="week">Queue for Monday</label>
      <button type="button" className="btn" aria-disabled={day <= minDay} onClick={() => setDay(day - 7)}>
        Previous week
      </button>
      <input
        type="date"
        id="week"
        min={dayToIso(dayZero, minDay)}
        max={dayToIso(dayZero, maxDay)}
        step={7}
        value={draft ?? week}
        onChange={(e) => change(e.target.value)}
        onPointerDown={() => {
          typing.current = false;
        }}
        onBlur={() => {
          typing.current = false;
          commitDraft();
        }}
        onKeyDown={(e) => {
          const arrow = !e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown');
          typing.current = arrow || /^(\d|Backspace|Delete)$/.test(e.key);
          if (e.key === 'Enter') commitDraft();
          if (e.key === 'Escape') setDraft(null);
        }}
      />
      <button type="button" className="btn" aria-disabled={day >= maxDay} onClick={() => setDay(day + 7)}>
        Next week
      </button>
      <button type="button" className="btn" aria-pressed={playing} onClick={toggle}>
        {playing ? 'Pause' : 'Play'}
      </button>
    </div>
  );
}
