// Small pickers that open where you clicked: a note's icon, a folder's colour.
import { signal } from '@preact/signals';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Notes, message } from '../lib/api';
import { focusOnMount } from '../lib/focus';
import { FOLDER_COLORS, colorVar, folderColor } from '../lib/folderColors';
import { onEscape } from '../lib/keys';
import { toast } from '../state/feedback';
import { reloadTree } from '../state/tree';
import { Icon } from './Icon';
import { NOTE_ICONS, NoteIcon } from './NoteIcon';

type Picker =
  | { kind: 'icon'; noteId: string; current: string; x: number; y: number }
  | { kind: 'color'; path: string; current: string; x: number; y: number };

const picker = signal<Picker | null>(null);

export const openIconPicker = (noteId: string, current: string, x: number, y: number) =>
  (picker.value = { kind: 'icon', noteId, current, x, y });
export const openColorPicker = (path: string, current: string, x: number, y: number) =>
  (picker.value = { kind: 'color', path, current, x, y });

export function PickerLayer() {
  const p = picker.value;
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!p) return;
    const close = (e: Event) => !ref.current?.contains(e.target as Node) && (picker.value = null);
    window.addEventListener('mousedown', close, true);
    const off = onEscape(() => (picker.value = null));
    return () => {
      window.removeEventListener('mousedown', close, true);
      off();
    };
  }, [p]);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || !p) return;
    const { width, height } = el.getBoundingClientRect();
    el.style.left = `${Math.max(8, Math.min(p.x, window.innerWidth - width - 8))}px`;
    el.style.top = `${Math.max(8, Math.min(p.y, window.innerHeight - height - 8))}px`;
  });
  if (!p) return null;
  return (
    <div class="picker" ref={ref} role="dialog">
      {p.kind === 'icon' ? <IconGrid p={p} /> : <Swatches p={p} />}
    </div>
  );
}

async function act(run: () => Promise<unknown>) {
  try {
    await run();
    await reloadTree();
  } catch (e) {
    toast(message(e));
  }
  picker.value = null;
}

function IconGrid({ p }: { p: Extract<Picker, { kind: 'icon' }> }) {
  const [q, setQ] = useState('');
  const shown = NOTE_ICONS.filter((n) => n.includes(q.trim().toLowerCase().replace(/\s+/g, '-')));
  return (
    <>
      <div class="picker-head">
        <input class="picker-search" ref={focusOnMount} placeholder="Search icons" value={q} onInput={(e) => setQ(e.currentTarget.value)} />
        {p.current && (
          <button class="quiet-btn" onClick={() => void act(() => Notes.SetIcon(p.noteId, ''))}>
            Remove
          </button>
        )}
      </div>
      <div class="icon-grid">
        {shown.map((name) => (
          <button
            key={name}
            class="icon-cell"
            title={name.replace(/-/g, ' ')}
            aria-pressed={name === p.current}
            onClick={() => void act(() => Notes.SetIcon(p.noteId, name))}
          >
            <NoteIcon name={name} size={18} />
          </button>
        ))}
        {shown.length === 0 && <span class="picker-empty">No icon matches</span>}
      </div>
    </>
  );
}

function Swatches({ p }: { p: Extract<Picker, { kind: 'color' }> }) {
  const auto = folderColor(p.path); // what "Automatic" means for this folder
  return (
    <div class="swatches">
      <button class="swatch-row" aria-pressed={!p.current} onClick={() => void act(() => Notes.SetFolderColor(p.path, ''))}>
        <span class="swatch" style={{ background: colorVar(auto) }} />
        Automatic
        <span class="muted">by depth</span>
        {!p.current && <Icon name="check" size={14} />}
      </button>
      {FOLDER_COLORS.map((c) => (
        <button key={c.key} class="swatch-row" aria-pressed={p.current === c.key} onClick={() => void act(() => Notes.SetFolderColor(p.path, c.key))}>
          <span class="swatch" style={{ background: colorVar(c.key) }} />
          {c.label}
          {p.current === c.key && <Icon name="check" size={14} />}
        </button>
      ))}
    </div>
  );
}
