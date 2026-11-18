import { useEffect, useState } from 'preact/hooks';
import { Notes, message, type notes } from '../../lib/api';
import { say } from '../../lib/decim';
import { ago } from '../../lib/time';
import { toast } from '../../state/feedback';
import { deleteForever, emptyTrash, reloadTrash, restore, trash, trashDays, untitled } from '../../state/trash';
import { Icon } from '../../ui/Icon';
import './trash.css';

const DAY = 86_400_000;

export function TrashView() {
  useEffect(() => void reloadTrash(), []);
  const list = trash.value;
  const [open, setOpen] = useState<string | null>(null);
  const [none] = useState(() => say('trashEmpty'));

  return (
    <div class="view">
      <div class="view-inner">
        <div class="trash-head">
          <h1>Trash</h1>
          {list.length > 0 && (
            <button class="quiet-btn trash-danger" onClick={() => void emptyTrash()}>
              <Icon name="trash" size={15} />
              Empty trash
            </button>
          )}
        </div>
        <p class="lede">Deleted notes wait here for {trashDays.value} days, then they're removed for good.</p>

        {list.length === 0 && <p class="muted trash-none">{none}</p>}

        <ul class="trash-list stagger">
          {list.map((t) => (
            <Row key={t.id} t={t} open={open === t.id} onToggle={() => setOpen(open === t.id ? null : t.id)} />
          ))}
        </ul>
      </div>
    </div>
  );
}

function Row({ t, open, onToggle }: { t: notes.Trashed; open: boolean; onToggle: () => void }) {
  const left = Math.max(0, trashDays.value - Math.floor((Date.now() - t.deletedAt) / DAY));
  return (
    <li class="trash-row" data-open={open}>
      <button class="trash-main" aria-expanded={open} onClick={onToggle} title={open ? 'Hide the note' : 'Show the note'}>
        <span class="trash-title" dir="auto">
          {untitled(t)}
        </span>
        <span class="trash-meta">
          {t.folder || 'Unfiled'} · deleted {ago(t.deletedAt)} · {left === 0 ? 'removed today' : `${left} ${left === 1 ? 'day' : 'days'} left`}
        </span>
      </button>
      <button class="quiet-btn" onClick={() => void restore(t)}>
        <Icon name="undo" size={14} />
        Restore
      </button>
      <button class="icon-btn trash-danger" title="Delete forever" aria-label={`Delete “${untitled(t)}” forever`} onClick={() => void deleteForever(t)}>
        <Icon name="trash" size={15} />
      </button>
      {open && <Preview id={t.id} />}
    </li>
  );
}

/** The note's text, read-only, so you can check it before restoring. */
function Preview({ id }: { id: string }) {
  const [text, setText] = useState<string | null>(null);
  useEffect(() => {
    let live = true;
    Notes.TrashedText(id)
      .then((t) => live && setText(t || ''))
      .catch((e) => toast(message(e)));
    return () => void (live = false);
  }, [id]);
  if (text === null) return <div class="trash-preview muted">Loading…</div>;
  return (
    <div class="trash-preview" dir="auto">
      {text.trim() ? text : <span class="muted">This note is empty.</span>}
    </div>
  );
}
