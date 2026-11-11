import { focusOnMount } from '../../lib/focus';
import { useState } from 'preact/hooks';
import { Schedule, message, type schedule } from '../../lib/api';
import { clockToMinutes } from '../../lib/time';
import { toast } from '../../state/feedback';
import { weekdays } from './WeekBlocks';

/** Add a weekly block, optionally for a limited number of weeks. */
export function BlockForm({ onDone }: { onDone: () => void }) {
  const [title, setTitle] = useState('');
  const [days, setDays] = useState<number[]>([new Date().getDay()]);
  const [start, setStart] = useState('09:00');
  const [end, setEnd] = useState('10:30');
  const [folder, setFolder] = useState('');
  const [weeks, setWeeks] = useState('');

  const toggleDay = (d: number) => setDays((ds) => (ds.includes(d) ? ds.filter((x) => x !== d) : [...ds, d]));

  const save = async () => {
    if (!title.trim() || days.length === 0) return;
    const n = parseInt(weeks, 10);
    const until = n > 0 ? Date.now() + n * 7 * 86_400_000 : null;
    try {
      for (const d of days) {
        await Schedule.PutBlock({
          id: '',
          title: title.trim(),
          weekday: d,
          startMin: clockToMinutes(start),
          endMin: clockToMinutes(end),
          folder: folder.trim(),
          validFrom: null,
          validUntil: until,
        } as unknown as schedule.Block);
      }
      onDone();
    } catch (e) {
      toast(message(e));
    }
  };

  return (
    <div class="block-form">
      <input class="field" ref={focusOnMount} placeholder="What is it? e.g. Data Structures" value={title} onInput={(e) => setTitle(e.currentTarget.value)} />
      <div class="day-pills" role="group" aria-label="Days">
        {weekdays.map((w, i) => (
          <button key={w} class="day-pill" aria-pressed={days.includes(i)} onClick={() => toggleDay(i)}>
            {w}
          </button>
        ))}
      </div>
      <div class="block-form-row">
        <label>
          <span class="label">From</span>
          <input class="field" type="time" value={start} onInput={(e) => setStart(e.currentTarget.value)} />
        </label>
        <label>
          <span class="label">To</span>
          <input class="field" type="time" value={end} onInput={(e) => setEnd(e.currentTarget.value)} />
        </label>
        <label>
          <span class="label">For</span>
          <span class="weeks">
            <input class="field" inputMode="numeric" placeholder="∞" value={weeks} onInput={(e) => setWeeks(e.currentTarget.value.replace(/\D/g, ''))} />
            <span class="muted">weeks</span>
          </span>
        </label>
      </div>
      <input class="field" placeholder={`Folder (defaults to “${title.trim() || 'the title'}”)`} value={folder} onInput={(e) => setFolder(e.currentTarget.value)} />
      <div class="block-form-actions">
        <button class="quiet-btn" onClick={onDone}>
          Cancel
        </button>
        <button class="quiet-btn" data-accent disabled={!title.trim() || days.length === 0} onClick={() => void save()}>
          Add
        </button>
      </div>
    </div>
  );
}
