// The panes on screen, how they share the writing area, and which one you're
// in. With one pane the app looks and works as if there were no panes at all.
// A note is open in one pane at most, so two editors never write the same note.
import { batch, computed, signal } from '@preact/signals';
import { insert, leaves, MIN, needs, neighbour, remove, setRatio, swap, type Layout, type Side } from '../lib/layout';
import { toast } from './feedback';
import { NotePane } from './notePane';

export const MAX_PANES = 4;

let onGone: (pane: NotePane) => Promise<void> = async (pane) => pane.clear();
/** What to do when a pane's note was deleted somewhere else. */
export function whenGone(fn: typeof onGone) {
  onGone = fn;
}
const create = () => new NotePane((p) => onGone(p));

const first = create();
/** Oldest first, wherever they are: moving a pane must not rebuild its editor. */
export const panes = signal<NotePane[]>([first]);
export const layout = signal<Layout>(first.id);
export const focused = signal<NotePane>(first);

/** Notes on screen in any pane. */
export const openIds = computed(() => new Set(panes.value.map((p) => p.note.value?.id)));

export const isSplit = computed(() => panes.value.length > 1);

/** The writing area's size, in the page's own pixels (features/editor/Panes.tsx). */
export const area = signal({ width: Infinity, height: Infinity });

/** The panes don't fit right now: only the one you're in shows, and the others come back with the room. */
export const cramped = computed(() => {
  const least = needs(layout.value);
  return isSplit.value && (area.value.width < least.width || area.value.height < least.height);
});

const byId = (id: string) => panes.peek().find((p) => p.id === id)!;

/** The panes in the order they're seen. */
export const inOrder = () => leaves(layout.peek()).map(byId);

/** The pane a note is open in (or opening in), if any. */
export const paneOf = (noteId: string) => panes.peek().find((p) => p.holds(noteId));
/** The pane showing a note right now, if any. */
export const showing = (noteId: string) => panes.peek().find((p) => p.note.peek()?.id === noteId);

export function focusPane(pane: NotePane) {
  if (panes.peek().includes(pane)) focused.value = pane;
}

/** Put the cursor in a pane: in its note, or just there when it shows none. */
export function takeFocus(pane: NotePane) {
  const editor = pane.note.peek() && !pane.sealed.peek() ? pane.editor.peek() : null;
  if (editor) editor.view.focus();
  else document.getElementById(pane.id)?.focus({ preventScroll: true });
}

/** Go to a pane to write in it. */
export function enterPane(pane: NotePane) {
  focusPane(pane);
  if (cramped.peek()) requestAnimationFrame(() => takeFocus(pane)); // it has to show first
  else takeFocus(pane);
}

/** Go to the next pane (1) or the one before (-1), in the order they're seen. */
export function cyclePane(dir: 1 | -1) {
  const all = inOrder();
  enterPane(all[(all.indexOf(focused.peek()) + dir + all.length) % all.length]);
}

/** Whether a pane has the room to be split that way. */
export function canSplit(pane: NotePane, side: Side): boolean {
  const el = document.getElementById(pane.id);
  if (!el) return false;
  return side === 'left' || side === 'right' ? el.offsetWidth >= MIN.width * 2 : el.offsetHeight >= MIN.height * 2;
}

/** A new, empty pane beside another, and go to it. Null, with the reason said, when there's no room. */
export function splitPane(at: NotePane = focused.peek(), side?: Side): NotePane | null {
  if (panes.peek().length >= MAX_PANES) {
    toast(`${MAX_PANES} panes is the most. Close one first.`);
    return null;
  }
  const where = side ?? (['right', 'bottom'] as const).find((s) => canSplit(at, s));
  if (!where || cramped.peek() || !canSplit(at, where)) {
    toast("There's no room for another pane. Make the window bigger or close a side pane.");
    return null;
  }
  const pane = create();
  batch(() => {
    panes.value = [...panes.peek(), pane];
    layout.value = insert(layout.peek(), at.id, where, pane.id);
    focused.value = pane;
  });
  return pane;
}

/** Take a pane away; its neighbour gets the space. The last one stays. Save its note first (settle). */
export function removePane(pane: NotePane) {
  const rest = remove(layout.peek(), pane.id);
  if (rest === null || !panes.peek().includes(pane)) return;
  const next = byId(neighbour(layout.peek(), pane.id)!);
  const writing = !!document.getElementById(pane.id)?.contains(document.activeElement);
  batch(() => {
    if (focused.peek() === pane) focused.value = next;
    layout.value = rest;
    panes.value = panes.peek().filter((p) => p !== pane);
  });
  if (writing) enterPane(next);
}

/** Move a pane to one side of another, or trade places with it. */
export function movePane(pane: NotePane, target: NotePane, side: Side | 'centre') {
  if (pane !== target) {
    const l = layout.peek();
    layout.value = side === 'centre' ? swap(l, pane.id, target.id) : insert(remove(l, pane.id)!, target.id, side, pane.id);
  }
  focusPane(pane);
}

export function resizeSplit(path: string, ratio: number) {
  layout.value = setRatio(layout.peek(), path, Math.max(0.05, Math.min(0.95, ratio)));
}

/** Start with these panes instead (state/session.ts). `build` gets a way to make each one. */
export function startWith(build: (pane: () => NotePane) => { layout: Layout; focused: NotePane }) {
  const made: NotePane[] = [];
  const start = build(() => {
    const p = create();
    made.push(p);
    return p;
  });
  batch(() => {
    panes.value = made;
    layout.value = start.layout;
    focused.value = start.focused;
  });
}
