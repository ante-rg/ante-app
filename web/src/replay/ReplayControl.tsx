import { useEffect, useRef, useState } from 'react';
import { formatCount } from '../format';
import { useReplayDay } from './ReplayDay';

const TICK_MS = 400;

export function ReplayControl() {
  const { day, minDay, maxDay, setDay } = useReplayDay();
  const [playing, setPlaying] = useState(false);
  const [draft, setDraft] = useState<string | null>(null);
  const dayRef = useRef(day);
  dayRef.current = day;

  useEffect(() => {
    if (!playing) return;
    const id = setInterval(() => {
      const next = dayRef.current + 1;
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

  function commitDraft() {
    if (draft !== null && /^\d+$/.test(draft)) setDay(Number(draft));
    setDraft(null);
  }

  return (
    <div className="replay">
      <label htmlFor="day">Data as of day</label>
      <input
        type="range"
        id="day"
        min={minDay}
        max={maxDay}
        value={day}
        onChange={(e) => setDay(Number(e.target.value))}
      />
      <input
        type="text"
        inputMode="numeric"
        className="day"
        aria-label="Go to day"
        value={draft ?? day}
        onFocus={(e) => e.target.select()}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commitDraft}
        onKeyDown={(e) => {
          if (e.key === 'Enter') commitDraft();
          if (e.key === 'Escape') setDraft(null);
        }}
      />
      <span className="soft">of {formatCount(maxDay)}</span>
      <button type="button" className="btn" aria-pressed={playing} onClick={toggle}>
        {playing ? 'Pause' : 'Play'}
      </button>
    </div>
  );
}
