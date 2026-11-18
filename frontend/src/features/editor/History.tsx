// Version history: earlier states of the open note, kept when you come back
// to edit after a while and before the assistant changes it. Pick one to
// read it; restore puts it back (and keeps what's there now as a version).
import { signal } from '@preact/signals';
import { useEffect, useRef, useState } from 'preact/hooks';
import { Notes, message, type notes } from '../../lib/api';
import { ASSISTANT } from '../../lib/assistant';
import { say } from '../../lib/decim';
import { useFocusTrap } from '../../lib/a11y';
import { onEscape } from '../../lib/keys';
import { clock, day } from '../../lib/time';
import { toast } from '../../state/feedback';
import { current, flush } from '../../state/notes';
import { Icon } from '../../ui/Icon';
import './history.css';

export const historyOpen = signal(false);

const why: Record<string, string> = {
  edit: 'Before you edited it',
  assistant: `Before ${ASSISTANT} changed it`,
  restore: 'Before a restore',
  sync: 'Before another computer changed it',
  conflict: 'Edited on two computers: the other edit won',
};

function when(ms: number): string {
  const d = new Date(ms), today = new Date();
  const yesterday = new Date(today);
  yesterday.setDate(today.getDate() - 1);
  const same = (a: Date, b: Date) => a.toDateString() === b.toDateString();
  const t = clock(ms);
  if (same(d, today)) return `Today ${t}`;
  if (same(d, yesterday)) return `Yesterday ${t}`;
  return `${day(ms)}, ${t}`;
}

export function HistoryDialog() {
  const open = historyOpen.value;
  const note = current.value;
  const box = useRef<HTMLDivElement>(null);
  const [list, setList] = useState<notes.Version[] | null>(null);
  const [pick, setPick] = useState<string | null>(null);
  const [text, setText] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  useFocusTrap(box, open && !!note);
  useEffect(() => (open ? onEscape(() => (historyOpen.value = false)) : undefined), [open]);

  const load = async (id: string) => {
    const v = (await Notes.Versions(id)) ?? [];
    setList(v);
    setPick(v[0]?.id ?? null);
  };
  useEffect(() => {
    if (!open || !note) return;
    setList(null);
    void load(note.id).catch((e) => toast(message(e)));
  }, [open, note?.id]);
  useEffect(() => {
    setText(null);
    if (!pick || !note) return;
    let live = true;
    Notes.VersionText(note.id, pick)
      .then((t) => live && setText(t ?? ''))
      .catch((e) => toast(message(e)));
    return () => void (live = false);
  }, [pick]);

  if (!open || !note) return null;
  const chosen = list?.find((v) => v.id === pick);

  const restore = async () => {
    if (!chosen) return;
    setBusy(true);
    try {
      await flush(); // your unsaved typing lands first, so it's kept as a version too
      await Notes.RestoreVersion(note.id, chosen.id);
      toast(say('restored'));
      historyOpen.value = false;
    } catch (e) {
      toast(message(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div class="scrim scrim-fit" onClick={() => (historyOpen.value = false)}>
      <div ref={box} class="dialog history" role="dialog" aria-modal="true" aria-labelledby="history-title" onClick={(e) => e.stopPropagation()}>
        <div class="history-head">
          <h3 id="history-title">Version history</h3>
          <button class="icon-btn" aria-label="Close" onClick={() => (historyOpen.value = false)}>
            <Icon name="close" size={15} />
          </button>
        </div>
        {list && list.length === 0 && (
          <p class="muted history-none">
            No earlier versions yet. One is kept when you come back to edit this note after a while, and before {ASSISTANT} changes it.
          </p>
        )}
        {list && list.length > 0 && (
          <div class="history-body">
            <ul class="history-list" role="listbox" aria-label="Versions">
              {list.map((v) => (
                <li key={v.id}>
                  <button role="option" aria-selected={v.id === pick} class="history-item" onClick={() => setPick(v.id)}>
                    <span class="history-when">{when(v.createdAt)}</span>
                    <span class="history-why">
                      {why[v.reason] ?? 'Earlier'} · {v.chars.toLocaleString()} characters
                    </span>
                  </button>
                </li>
              ))}
            </ul>
            <div class="history-preview">
              <p class="history-title" dir="auto">
                {chosen?.title || 'Untitled'}
              </p>
              <div class="history-text" dir="auto">
                {text === null ? <span class="muted">Loading…</span> : text.trim() ? text : <span class="muted">Empty.</span>}
              </div>
              <div class="dialog-actions">
                <button class="quiet-btn" data-accent disabled={!chosen || busy} onClick={() => void restore()}>
                  <Icon name="undo" size={14} />
                  Restore this version
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
