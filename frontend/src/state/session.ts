// The session: what was open last time (the notes, how the panes shared the
// screen, the assistant pane) and where you've been in each pane, so Alt+← /
// Alt+→ step through its notes like a browser. The file tree's state already
// persists in state/tree.ts.
//
// History is two stacks per pane: opening a note pushes the one you leave
// onto `back` and clears `forward` (NotePane.show); going back moves it
// across. Each step is O(1), both are capped, and notes that were deleted
// since are skipped when reached rather than searched for up front.
import { effect } from '@preact/signals';
import { Notes } from '../lib/api';
import type { Layout, Split } from '../lib/layout';
import { restoring, whenClosed } from './notes';
import { pushed, type NotePane } from './notePane';
import { focused, isSplit, layout, MAX_PANES, paneOf, panes, removePane, startWith } from './split';
import { agentOpen, go, view } from './ui';

const KEY = 'thynote.session';

type SavedPane = { note?: string; back?: string[]; forward?: string[] };
type SavedLayout = SavedPane | { dir: Split['dir']; ratio: number; a: SavedLayout; b: SavedLayout };
/** The pane you were in, and all of them when there were several. */
type Saved = SavedPane & { agent?: boolean; split?: SavedLayout };

function load(): Saved {
  try {
    const s = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Saved | null;
    return s && typeof s === 'object' ? s : {};
  } catch {
    return {}; // storage unavailable or damaged: start fresh
  }
}

const saved = load();
const ids = (list: unknown) => (Array.isArray(list) ? list.filter((x): x is string => typeof x === 'string') : []);

/** The note each pane had last time, reopened by restoreSession. */
const last = new Map<NotePane, string | undefined>();
agentOpen.value = !!saved.agent;

startWith((pane) => {
  const open = (s: SavedPane) => {
    const p = pane();
    p.back.value = ids(s.back);
    p.forward.value = ids(s.forward);
    last.set(p, s.note);
    return p;
  };
  // Several panes, if what was saved still makes sense; otherwise just the one you were in.
  const notes = saved.split ? notesIn(saved.split) : [];
  if (saved.split && notes.length > 1 && notes.length <= MAX_PANES && new Set(notes).size === notes.length) {
    const build = (s: SavedLayout): Layout =>
      'a' in s ? { dir: s.dir, ratio: Math.max(0.05, Math.min(0.95, s.ratio)), a: build(s.a), b: build(s.b) } : open(s).id;
    const l = build(saved.split);
    return { layout: l, focused: [...last].find(([, note]) => note === saved.note)?.[0] ?? [...last.keys()][0] };
  }
  const only = open(saved);
  return { layout: only.id, focused: only };
});

/** The notes in a saved layout, or none if it's damaged. */
function notesIn(s: SavedLayout): string[] {
  if (!s || typeof s !== 'object') return [];
  if (!('a' in s)) return typeof s.note === 'string' ? [s.note] : [];
  if ((s.dir !== 'row' && s.dir !== 'column') || !Number.isFinite(s.ratio)) return [];
  const [a, b] = [notesIn(s.a), notesIn(s.b)];
  return a.length && b.length ? [...a, ...b] : [];
}

// ---------- stepping through a pane's history ----------

/** Take notes off a stack until one opens; false if none does. */
async function openLast(pane: NotePane, stack: NotePane['back'], leaving?: string): Promise<boolean> {
  while (stack.peek().length) {
    const id = stack.peek().at(-1)!;
    stack.value = stack.peek().slice(0, -1);
    // Skip what was deleted since, or is open in another pane.
    if (id === leaving || paneOf(id) || !(await exists(id))) continue;
    if (await pane.open(id, true)) return true;
    stack.value = pushed(stack.peek(), id); // it stayed where it is: so does the history
    return false;
  }
  return false;
}

/** Open the note before (dir -1) or after (dir 1) this one in the pane's history. */
async function step(dir: -1 | 1) {
  if (view.peek() !== 'note') return go('note'); // first step: back to the note itself
  const pane = focused.peek();
  const [from, to] = dir < 0 ? [pane.back, pane.forward] : [pane.forward, pane.back];
  const here = pane.note.peek()?.id;
  if ((await openLast(pane, from, here)) && here) to.value = pushed(to.peek(), here);
}

let steps = Promise.resolve(); // pressed quickly, they still happen one after the other
const queue = (dir: -1 | 1) => void (steps = steps.then(() => step(dir)));
export const goBack = () => queue(-1);
export const goForward = () => queue(1);

async function exists(id: string): Promise<boolean> {
  try {
    await Notes.Get(id);
    return true;
  } catch {
    return false;
  }
}

// When a pane's note is deleted: back to the note open there before it,
// skipping anything deleted too. With nowhere to go, the pane closes; the
// last one stays, with no note open.
whenClosed(async (pane) => {
  const gone = pane.note.peek()?.id;
  if (await openLast(pane, pane.back, gone)) return;
  if (pane.note.peek()?.id !== gone) return; // another note was opened there meanwhile
  pane.clear();
  removePane(pane);
});

/** Close a pane after saving its note. The last one stays, showing the empty screen; Alt+← reopens its note. */
export async function closePane(pane: NotePane = focused.peek()) {
  const id = pane.note.peek()?.id;
  if (!(await pane.settle())) return; // nothing typed is lost
  if (isSplit.peek()) return removePane(pane);
  if (!id) return;
  pane.back.value = pushed(pane.back.peek(), id);
  pane.forward.value = [];
  pane.clear();
}

/** Back to one pane: this one. */
export async function closeOthers(keep: NotePane) {
  for (const p of panes.peek()) if (p !== keep) await closePane(p);
}

// ---------- saving and restoring ----------

const describe = (p: NotePane): SavedPane => ({ note: p.note.value?.id ?? '', back: p.back.value, forward: p.forward.value });

/** The layout with what's in it. Panes with no note aren't worth bringing back. */
function describeAll(l: Layout, all: NotePane[]): SavedLayout | null {
  if (typeof l === 'string') {
    const s = describe(all.find((p) => p.id === l)!);
    return s.note ? s : null;
  }
  const [a, b] = [describeAll(l.a, all), describeAll(l.b, all)];
  return a && b ? { dir: l.dir, ratio: l.ratio, a, b } : (a ?? b);
}

let timer = 0;
effect(() => {
  if (restoring.value) return; // not everything from last time is back yet
  // Read every signal that matters, so any change schedules a save.
  // A closed note saves as "" so the next start shows the empty screen too.
  const all = isSplit.value ? describeAll(layout.value, panes.value) : null;
  const s: Saved = { ...(all && !('a' in all) ? all : describe(focused.value)), agent: agentOpen.value };
  if (all && 'a' in all) s.split = all;
  clearTimeout(timer);
  timer = window.setTimeout(() => persist(s), 300);
});

function persist(s: Saved) {
  try {
    localStorage.setItem(KEY, JSON.stringify(s));
  } catch {
    /* storage unavailable: the session just won't come back */
  }
}

/** At startup: the notes that were open last time, else the latest one. */
export async function restoreSession() {
  try {
    if (!isSplit.peek() && saved.note === '') return; // it was closed last time: start on the empty screen
    await Promise.all(
      [...last].map(async ([pane, id]) => {
        if (id && (await exists(id))) await pane.open(id, true);
        if (pane.isEmpty()) removePane(pane); // gone since; the last pane stays
      }),
    );
    if (isSplit.peek() || !focused.peek().isEmpty()) return;
    const recent = await Notes.Recent(1);
    if (recent?.length) await focused.peek().open(recent[0].id, true);
  } finally {
    restoring.value = false;
  }
}
