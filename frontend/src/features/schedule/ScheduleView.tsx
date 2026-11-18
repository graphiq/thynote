import { focusOnMount } from '../../lib/focus';
import { useEffect, useMemo, useState } from 'preact/hooks';
import { Schedule, message, on, type schedule } from '../../lib/api';
import { clock, day } from '../../lib/time';
import { refreshContext } from '../../state/context';
import { confirm, toast } from '../../state/feedback';
import { pretty } from '../../lib/format';
import { Icon } from '../../ui/Icon';
import { Ring } from '../../ui/Ring';
import { BlockForm } from './BlockForm';
import { WeekBlocks } from './WeekBlocks';
import './schedule.css';

export function ScheduleView() {
  const [active, setActive] = useState<schedule.Context | null>(null);
  const [calendars, setCalendars] = useState<schedule.CalendarSource[]>([]);
  const [events, setEvents] = useState<schedule.Event[]>([]);
  const [blocks, setBlocks] = useState<schedule.Block[]>([]);
  useEffect(() => () => void refreshContext(), []); // edits here can change the top bar's context
  const [adding, setAdding] = useState(false);

  const load = async () => {
    const [a, c, e, b] = await Promise.all([Schedule.Active(), Schedule.Calendars(), Schedule.Upcoming(7), Schedule.Blocks()]);
    setActive(a ?? null);
    setCalendars(c ?? []);
    setEvents(e ?? []);
    setBlocks(b ?? []);
  };
  useEffect(() => {
    void load();
    return on('schedule:changed', () => void load()); // edited on another computer
  }, []);

  const importCalendar = async () => {
    try {
      const res = await Schedule.ImportCalendar();
      if (!res) return;
      const skipped = res.skippedAllDay ? `, ${res.skippedAllDay} all-day skipped` : '';
      toast(`Imported ${res.source}: ${res.events} events${skipped}`, { tone: 'state', icon: 'calendar' });
      void load();
    } catch (e) {
      toast(message(e));
    }
  };

  const removeCalendar = async (name: string) => {
    if (!(await confirm(`Remove “${name}”?`, 'Remove', 'Its events stop being used for context. Your notes are not affected.'))) return;
    await Schedule.RemoveCalendar(name);
    void load();
  };

  const byDay = useMemo(() => {
    const m = new Map<string, schedule.Event[]>();
    for (const e of events) {
      const k = day(e.startAt);
      m.set(k, [...(m.get(k) ?? []), e]);
    }
    return [...m.entries()];
  }, [events]);

  return (
    <div class="view">
      <div class="view-inner">
        <h1>Schedule</h1>
        <p class="lede">New notes are filed under whatever you're doing when you write them. Tell thynote your week, or bring your calendars.</p>

        <div class="now" data-active={!!active}>
          {active ? (
            <>
              <Ring start={active.startsAt} end={active.endsAt} size={16} />
              <span>
                Right now: <strong>{active.title}</strong> until {clock(active.endsAt)}
                <span class="muted"> · notes go to {pretty(active.folder)}</span>
              </span>
            </>
          ) : (
            <span class="muted">Nothing scheduled right now. New notes stay unfiled.</span>
          )}
        </div>

        <h2>Calendars</h2>
        {calendars.length === 0 && (
          <p class="muted help">
            Export an .ics file from Google Calendar (Settings › Import &amp; export), Outlook (File › Save calendar) or Apple
            Calendar (File › Export), then import it here. Recurring events are understood; re-import to refresh.
          </p>
        )}
        <ul class="rows">
          {calendars.map((c) => (
            <li key={c.name} class="row">
              <Icon name="calendar" />
              <span class="row-main">{c.name}</span>
              <span class="muted">{c.events} upcoming</span>
              <button class="icon-btn row-hover" title="Remove calendar" onClick={() => void removeCalendar(c.name)}>
                <Icon name="trash" size={16} />
              </button>
            </li>
          ))}
        </ul>
        <button class="quiet-btn" data-strong onClick={() => void importCalendar()}>
          <Icon name="upload" size={16} />
          Import .ics
        </button>

        {byDay.length > 0 && (
          <>
            <h2>Next 7 days</h2>
            {byDay.map(([d, list]) => (
              <div key={d} class="day">
                <div class="label">{d}</div>
                <ul class="rows">
                  {list.map((e) => (
                    <EventRow key={e.id} event={e} onChanged={load} />
                  ))}
                </ul>
              </div>
            ))}
          </>
        )}

        <h2>Every week</h2>
        <WeekBlocks blocks={blocks} onChanged={load} />
        {adding ? (
          <BlockForm
            onDone={() => {
              setAdding(false);
              void load();
            }}
          />
        ) : (
          <button class="quiet-btn" data-strong onClick={() => setAdding(true)}>
            <Icon name="plus" size={16} />
            Add a weekly block
          </button>
        )}
      </div>
    </div>
  );
}

/** An imported event; its folder can be remapped ("CS201 Lecture" → "Data Structures"). */
function EventRow({ event: e, onChanged }: { event: schedule.Event; onChanged: () => void }) {
  const [editing, setEditing] = useState(false);
  const [folder, setFolder] = useState(e.folder || e.title);
  const save = async () => {
    setEditing(false);
    if (folder.trim() === (e.folder || e.title)) return;
    await Schedule.SetEventFolder(e.source, e.title, folder.trim());
    onChanged();
  };
  return (
    <li class="row">
      <span class="row-time">
        {clock(e.startAt)}–{clock(e.endAt)}
      </span>
      <span class="row-main">{e.title}</span>
      {editing ? (
        <input
          class="field row-input"
          ref={focusOnMount}
          value={folder}
          onInput={(ev) => setFolder(ev.currentTarget.value)}
          onBlur={save}
          onKeyDown={(ev) => ev.key === 'Enter' && save()}
        />
      ) : (
        <button class="row-folder" onClick={() => setEditing(true)} title="Choose the folder notes go to">
          <Icon name="folder" size={14} />
          {pretty(e.folder || e.title)}
        </button>
      )}
    </li>
  );
}
