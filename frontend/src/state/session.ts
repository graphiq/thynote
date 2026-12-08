// The session: what was open last time (the note, the assistant pane) and
// where you've been, so Alt+← / Alt+→ step through notes like a browser.
// The file tree's state already persists in state/tree.ts.
//
// History is two stacks: opening a note pushes the one you leave onto
// `back` and clears `forward`; going back moves it across. Each step is
// O(1), both are capped, and notes that were deleted since are skipped
// when reached rather than searched for up front.
import { effect, signal } from '@preact/signals';
import { Notes } from '../lib/api';
import { current, flush, openLatest, openNote, restoring, whenClosed } from './notes';
import { agentOpen, go, view } from './ui';

const KEY = 'thynote.session';
const LIMIT = 50;

type Saved = { note?: string; agent?: boolean; back?: string[]; forward?: string[] };

function load(): Saved {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? '{}') as Saved;
  } catch {
    return {}; // storage unavailable or damaged: start fresh
  }
}

const saved = load();
const back = signal<string[]>(cap(saved.back));
const forward = signal<string[]>(cap(saved.forward));
agentOpen.value = !!saved.agent;

function cap(list: unknown): string[] {
  return Array.isArray(list) ? list.filter((x): x is string => typeof x === 'string').slice(-LIMIT) : [];
}

// ---------- recording where you've been ----------

let last = saved.note ?? ''; // the note open before the current one changed
let stepping = false; // a back/forward step is opening the note: don't record it

effect(() => {
  const id = current.value?.id;
  if (!id || id === last) return; // closed while switching, or the same note
  if (!stepping && last) {
    const b = back.peek();
    back.value = (b[b.length - 1] === last ? b : [...b, last]).slice(-LIMIT);
    forward.value = [];
  }
  last = id;
});

// ---------- stepping through it ----------

/** Open the note before (dir -1) or after (dir 1) this one in your history. */
async function step(dir: -1 | 1) {
  if (view.peek() !== 'note') return go('note'); // first step: back to the note itself
  const from = dir < 0 ? back : forward;
  const to = dir < 0 ? forward : back;
  const here = current.peek()?.id;
  while (from.peek().length) {
    const list = from.peek();
    const id = list[list.length - 1];
    from.value = list.slice(0, -1);
    if (id === here) continue;
    if (!(await exists(id))) continue; // deleted since: skip it
    stepping = true;
    try {
      await openNote(id);
    } finally {
      stepping = false;
    }
    if (here) to.value = [...to.peek(), here].slice(-LIMIT);
    return;
  }
}

async function exists(id: string): Promise<boolean> {
  try {
    await Notes.Get(id);
    return true;
  } catch {
    return false;
  }
}

export const goBack = () => void step(-1);

// When the open note is deleted: back to the note you had open before it,
// skipping anything deleted too. With nowhere to go, no note is open.
whenClosed(async () => {
  const gone = current.peek()?.id;
  last = '';
  while (back.peek().length) {
    const list = back.peek();
    const id = list[list.length - 1];
    back.value = list.slice(0, -1);
    if (id === gone || !(await exists(id))) continue;
    stepping = true;
    try {
      await openNote(id);
    } finally {
      stepping = false;
    }
    last = id;
    return;
  }
  current.value = null; // nowhere to go back to: the empty screen
});

export const goForward = () => void step(1);

/** Close the open note (Ctrl+W): the empty screen. Alt+← reopens it. */
export async function closeNote() {
  const id = current.peek()?.id;
  if (!id) return;
  await flush(); // nothing typed is lost
  const b = back.peek();
  back.value = (b[b.length - 1] === id ? b : [...b, id]).slice(-LIMIT);
  forward.value = [];
  last = '';
  current.value = null;
}

// ---------- saving and restoring ----------

let timer = 0;
effect(() => {
  // Read every signal that matters, so any change schedules a save.
  // A closed note saves as "" so the next start shows the empty screen too.
  const s: Saved = { note: current.value?.id ?? '', agent: agentOpen.value, back: back.value, forward: forward.value };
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

/** At startup: the note that was open last time, else the latest one. */
export async function restoreSession() {
  try {
    if (saved.note === '') return; // it was closed last time: start on the empty screen
    if (saved.note && (await exists(saved.note))) {
      stepping = true; // reopening isn't a new step in history
      try {
        await openNote(saved.note);
      } finally {
        stepping = false;
      }
      return;
    }
    last = ''; // that note is gone: don't record a step away from it
    await openLatest();
  } finally {
    restoring.value = false;
  }
}
