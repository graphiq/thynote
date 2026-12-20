// The notes that are open. Each pane looks after its own (state/notePane.ts);
// here is the pane you're in, seen as "the open note", and what opens, files
// and deletes notes across all of them.
import { computed, signal } from '@preact/signals';
import { Notes, message, on } from '../lib/api';
import { pretty } from '../lib/format';
import { isMac } from '../lib/keys';
import type { Side } from '../lib/layout';
import { toast } from './feedback';
import { declineSuggestion, type NotePane } from './notePane';
import { focused, focusPane, movePane, paneOf, panes, removePane, showing, splitPane, whenGone } from './split';
import { go } from './ui';

export { declineSuggestion };

/** The open note: the one in the pane you're in. */
export const current = computed(() => focused.value.note.value);
export const title = computed(() => focused.value.title.value);
/** The open note is locked: only the lock screen can be shown. */
export const sealed = computed(() => focused.value.sealed.value);
export const saveState = computed(() => focused.value.saveState.value);
export const filedBy = computed(() => focused.value.filedBy.value);
export const suggestion = computed(() => focused.value.suggestion.value);
/** True while startup reopens the last notes: the page stays blank meanwhile, so the empty screen never flashes. */
export const restoring = signal(true);

/** Save what's unsaved in every pane now. */
export const flush = () => Promise.all(panes.peek().map((p) => p.flush()));

window.addEventListener('blur', () => void flush());
document.addEventListener('visibilitychange', () => void flush());

// ---------- changes from elsewhere ----------

/**
 * Notes this window is deleting itself. Their change event arrives while
 * they're still open, and isn't news: the delete already said so, with Undo.
 */
const deletingHere = new Set<string>();

/** Run a delete made here, so it isn't reported a second time. */
export async function deleteHere<T>(ids: string[], run: () => Promise<T>): Promise<T> {
  ids.forEach((id) => deletingHere.add(id));
  try {
    return await run();
  } finally {
    // The change events land within moments; keep ignoring them a little longer.
    window.setTimeout(() => ids.forEach((id) => deletingHere.delete(id)), 2000);
  }
}

on<string>('notes:changed', (id) => {
  if (!deletingHere.has(id)) void showing(id)?.follow(id);
});
// Re-check once an open note has been re-indexed (its meaning changed).
on<string>('index:updated', (id) => void showing(id)?.refreshGuess());

// ---------- opening ----------

/** Open a note in the pane you're in, or go to the pane it's already open in. */
export async function openNote(id: string) {
  const there = paneOf(id);
  if (there) {
    focusPane(there);
    return go('note');
  }
  if (await focused.peek().open(id)) go('note');
}

/**
 * Open a note in a new pane beside another. A note that's already open moves
 * there if a side was chosen; otherwise you just go to it. False if it wasn't
 * possible.
 */
export async function openBeside(id: string, side?: Side, target: NotePane = focused.peek()): Promise<boolean> {
  const there = paneOf(id);
  go('note');
  if (there) {
    side ? movePane(there, target, side) : focusPane(there);
    return true;
  }
  // Nothing to be beside: an empty pane takes the note itself.
  const pane = target.note.peek() ? splitPane(target, side) : target;
  if (!pane) return false;
  if (await pane.open(id)) return true;
  if (pane !== target && pane.isEmpty()) removePane(pane);
  return false;
}

/** Open a note in this pane, or trade places with the pane it's already open in. */
export async function openInPane(id: string, pane: NotePane): Promise<boolean> {
  const there = paneOf(id);
  if (there) {
    movePane(there, pane, 'centre');
    return true;
  }
  focusPane(pane);
  return pane.open(id);
}

/** Follow a link to a note: beside this one with Ctrl (⌘ on macOS), like a browser's new tab. */
export const followNote = (e: MouseEvent | KeyboardEvent, id: string) => void ((isMac ? e.metaKey : e.ctrlKey) ? openBeside(id) : openNote(id));

/** New note. With a folder it goes straight there; otherwise it's filed by context. */
export async function newNote(folder?: string) {
  const pane = focused.peek();
  if (!(await pane.settle())) return;
  try {
    if (folder !== undefined) {
      const note = await Notes.CreateIn(folder);
      await pane.settle(); // typed while it was being made
      pane.show(note);
      return go('note');
    }
    const { note, filedBy: ctx, newFolder } = await Notes.Create();
    await pane.settle();
    pane.show(note, ctx ?? null);
    go('note');
    if (ctx) {
      toast(`Filed in ${pretty(ctx.folder)}`, {
        tone: 'state',
        icon: 'folder',
        action: {
          label: 'Undo',
          // Unfile it, and remove the folder if filing is what created it.
          run: () =>
            void fileNote(note.id, '').then(async () => {
              if (newFolder) await Notes.DeleteFolder(newFolder);
            }),
        },
      });
    }
  } catch (e) {
    toast(message(e));
  }
}

// ---------- filing ----------

async function fileNote(id: string, folder: string) {
  try {
    await Notes.Move(id, folder);
    const pane = showing(id);
    pane?.patch({ folder });
    if (pane && !folder) pane.filedBy.value = null;
    if (!folder) declineSuggestion(id); // unfiled on purpose: don't offer it straight back
  } catch (e) {
    toast(message(e));
  }
}

export async function moveCurrent(folder: string) {
  const n = current.peek();
  if (n) await fileNote(n.id, folder);
}

// ---------- deleting ----------

/**
 * After a pane's note is deleted: the session goes back to the note open
 * there before it (state/session.ts). Until that's wired, nothing is open.
 */
let afterClose: (pane: NotePane) => Promise<void> = async (pane) => pane.clear();
export function whenClosed(fn: typeof afterClose) {
  afterClose = fn;
}

/** These notes were deleted: no pane keeps showing one. */
export async function leaveDeleted(ids: string[]) {
  for (const pane of panes.peek()) {
    if (ids.includes(pane.note.peek()?.id ?? '')) await afterClose(pane);
  }
}

const undoDelete = (id: string) => ({ label: 'Undo', run: () => void Notes.Restore(id).then(() => openNote(id)) });

/** Soft delete of a pane's note, with an undo instead of a confirmation dialog. */
export async function deleteOpen(pane: NotePane) {
  const n = pane.note.peek();
  if (!n) return;
  await pane.flush();
  try {
    await deleteHere([n.id], async () => {
      await Notes.Delete(n.id);
      toast(`Deleted “${n.title || 'Untitled'}”`, { action: undoDelete(n.id) });
      await leaveDeleted([n.id]);
    });
  } catch (e) {
    toast(message(e));
  }
}

whenGone(async (pane) => {
  const n = pane.note.peek()!;
  toast(`“${pane.title.peek() || n.title || 'Untitled'}” was deleted`, { action: undoDelete(n.id) });
  await afterClose(pane);
});
