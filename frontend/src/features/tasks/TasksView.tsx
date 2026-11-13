import { useEffect, useMemo, useState } from 'preact/hooks';
import { Tasks, message, on, type tasks } from '../../lib/api';
import { due } from '../../lib/time';
import { toast } from '../../state/feedback';
import { openNote } from '../../state/notes';
import { Icon } from '../../ui/Icon';
import './tasks.css';

type Group = { name: string; items: tasks.Task[] };

function group(list: tasks.Task[], now = Date.now()): Group[] {
  const today = new Date(now);
  today.setHours(0, 0, 0, 0);
  const startOfToday = today.getTime();
  const endOfToday = startOfToday + 86_400_000;
  const groups: Group[] = [
    { name: 'Overdue', items: [] },
    { name: 'Today', items: [] },
    { name: 'Upcoming', items: [] },
    { name: 'Whenever', items: [] },
  ];
  for (const t of list) {
    if (t.done) continue;
    // A date-only task is overdue from the next day; a timed one from its time.
    const late = t.dueAt != null && (t.hasTime ? t.dueAt < now : t.dueAt < startOfToday);
    if (t.dueAt == null) groups[3].items.push(t);
    else if (late) groups[0].items.push(t);
    else if (t.dueAt < endOfToday) groups[1].items.push(t);
    else groups[2].items.push(t);
  }
  return groups.filter((g) => g.items.length);
}

export function TasksView() {
  const [list, setList] = useState<tasks.Task[] | null>(null);
  const [showDone, setShowDone] = useState(false);
  const [draft, setDraft] = useState('');

  const load = () => Tasks.List(showDone).then((l) => setList(l ?? []));
  useEffect(() => {
    void load();
    return on('tasks:changed', () => void load());
  }, [showDone]);

  const groups = useMemo(() => group(list ?? []), [list]);
  const done = useMemo(() => (list ?? []).filter((t) => t.done), [list]);

  const toggle = async (t: tasks.Task) => {
    setList((l) => l!.map((x) => (x.id === t.id ? ({ ...x, done: !x.done } as tasks.Task) : x))); // optimistic
    try {
      await Tasks.SetDone(t.id, !t.done);
    } catch (e) {
      toast(message(e));
      void load();
    }
  };

  const add = async () => {
    const text = draft.trim();
    if (!text) return;
    setDraft('');
    try {
      await Tasks.Add(text);
      void load();
    } catch (e) {
      toast(message(e));
    }
  };

  return (
    <div class="view">
      <div class="view-inner">
        <h1>Tasks</h1>
        <p class="lede">
          Picked up from your notes as you write: checkboxes, “TODO”, “remember to…”, and anything with a due date.
        </p>

        <div class="task-add">
          <Icon name="plus" />
          <input
            placeholder="Add a task, e.g. “send draft friday 5pm”"
            value={draft}
            onInput={(e) => setDraft(e.currentTarget.value)}
            onKeyDown={(e) => e.key === 'Enter' && void add()}
          />
        </div>

        {list && groups.length === 0 && !showDone && <p class="muted tasks-empty">Nothing to do. Nice.</p>}

        {groups.map((g) => (
          <section key={g.name} class="task-group">
            <h2 class="label" data-urgent={g.name === 'Overdue' || g.name === 'Today'}>
              {g.name}
            </h2>
            <ul class="task-list stagger">
              {g.items.map((t) => (
                <TaskRow key={t.id} task={t} onToggle={toggle} urgent={g.name === 'Overdue'} />
              ))}
            </ul>
          </section>
        ))}

        <button class="quiet-btn tasks-done-toggle" onClick={() => setShowDone(!showDone)}>
          {showDone ? 'Hide completed' : 'Show completed'}
        </button>
        {showDone && done.length > 0 && (
          <ul class="task-list">
            {done.map((t) => (
              <TaskRow key={t.id} task={t} onToggle={toggle} />
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function TaskRow({ task: t, onToggle, urgent }: { task: tasks.Task; onToggle: (t: tasks.Task) => void; urgent?: boolean }) {
  return (
    <li class="task" data-done={t.done}>
      <button class="task-check" role="checkbox" aria-checked={t.done} onClick={() => onToggle(t)}>
        {t.done && <Icon name="check" size={13} />}
      </button>
      <span class="task-text">
        {t.source === 'suggested' && (
          <span class="task-suggested" title="Suggested by smarter task extraction. Dismiss it if it isn't a task.">
            <Icon name="spark" size={12} />
          </span>
        )}
        {t.text}
        {/* Where it came from, right after the task rather than mid-row. */}
        {t.noteId && (
          <button class="task-source" onClick={() => void openNote(t.noteId)} title="Open the note this came from">
            {t.noteTitle || 'Untitled'}
          </button>
        )}
      </span>
      {t.source === 'suggested' && !t.done && (
        <button class="task-dismiss" title="Not a task: dismiss" onClick={() => void dismiss(t)}>
          <Icon name="close" size={13} />
        </button>
      )}
      {t.dueAt != null && (
        <span class="task-due" data-urgent={urgent}>
          {due(t.dueAt, t.hasTime)}
        </span>
      )}
    </li>
  );
}

async function dismiss(t: tasks.Task) {
  try {
    await Tasks.Dismiss(t.id); // the list refreshes on "tasks:changed"
  } catch (e) {
    toast(message(e));
  }
}
