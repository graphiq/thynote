// The open note and its save lifecycle. The editor owns the document; this
// module only asks for the body when it's actually time to save, so typing
// never serialises the document or re-renders anything.
import { batch, computed, signal } from '@preact/signals';
import { Notes, Search, message, on, type notes, type schedule } from '../lib/api';
import { pretty } from '../lib/format';
import { activeContext } from './context';
import { toast } from './feedback';
import { go } from './ui';

export type SaveState = 'saved' | 'pending' | 'saving' | 'error';

export const current = signal<notes.Note | null>(null);
export const title = signal('');
/** The open note is locked: its text isn't here, and only the lock screen can be shown. */
export const sealed = computed(() => !!current.value?.locked && !current.value.open);
/** Goes up when the editor must load the open note again from scratch (reloadCurrent). */
export const reloads = signal(0);
export const saveState = signal<SaveState>('saved');
/** True while startup reopens the last note: the page stays blank meanwhile, so the empty screen never flashes. */
export const restoring = signal(true);
/** Set when a new note was filed automatically from the schedule. */
export const filedBy = signal<schedule.Context | null>(null);

/** Notes the user chose to keep unfiled this session (undo, remove, dismiss). */
const declined = signal<Set<string>>(new Set());

/** A folder guessed from what the open note is about (local vectors, no tokens). */
const contentGuess = signal<{ noteId: string; folder: string } | null>(null);

export type Offer = { folder: string; why: 'schedule' | 'content'; context?: string };

/**
 * Offer to file the open, unfiled note. What you're doing now (schedule)
 * comes first; otherwise what the note is about. Live: it appears however
 * the note was made, as soon as a block starts or the note says enough,
 * unless the user already said no for this note.
 */
export const suggestion = computed<Offer | null>(() => {
  const n = current.value;
  if (!n || n.folder || declined.value.has(n.id)) return null;
  const ctx = activeContext.value;
  if (ctx) return { folder: ctx.folder, why: 'schedule', context: ctx.title };
  const g = contentGuess.value;
  return g && g.noteId === n.id ? { folder: g.folder, why: 'content' } : null;
});

async function refreshGuess() {
  const n = current.peek();
  if (!n || n.folder) {
    contentGuess.value = null;
    return;
  }
  const g = await Search.SuggestFolder(n.id).catch(() => null);
  if (current.peek()?.id === n.id) contentGuess.value = g ? { noteId: n.id, folder: g.folder } : null;
}

// Re-check once the open note has been re-indexed (its meaning changed).
on<string>('index:updated', (id) => id === current.peek()?.id && void refreshGuess());

/** Keep this note unfiled; stop offering. */
export function declineSuggestion(id: string) {
  declined.value = new Set(declined.peek()).add(id);
}

const SAVE_DELAY = 600;
let getBody: (() => string) | null = null;
let timer: number | undefined;
let version = 0; // bumps on every edit
let chain: Promise<void> = Promise.resolve();
let failures = 0;

let replaceBody: ((body: string) => void) | null = null;

/** The editor registers how to read its document, and how to replace it. */
export function attachBody(read: (() => string) | null, replace: ((body: string) => void) | null = null) {
  getBody = read;
  replaceBody = replace;
}

// The open note can change elsewhere: a task ticked in the task list, the
// assistant appending to it. Show the new version, unless there's unsaved
// typing (then the user's version is saved and wins).
on<string>('notes:changed', (id) => void followExternal(id));

/**
 * Notes this window is deleting itself. Their change event arrives while
 * they're still open, and isn't news: the delete already said so, with Undo.
 */
const deletingHere = new Set<string>();

/** Run a delete made here, so followExternal doesn't report it a second time. */
export async function deleteHere<T>(ids: string[], run: () => Promise<T>): Promise<T> {
  ids.forEach((id) => deletingHere.add(id));
  try {
    return await run();
  } finally {
    // The change events land within moments; keep ignoring them a little longer.
    window.setTimeout(() => ids.forEach((id) => deletingHere.delete(id)), 2000);
  }
}

async function followExternal(id: string) {
  if (current.peek()?.id !== id || deletingHere.has(id)) return;
  await chain; // let our own in-flight save land first
  let fresh: notes.Note;
  try {
    fresh = await Notes.Get(id);
  } catch (e) {
    // Deleted elsewhere (the assistant, another window): don't leave it open.
    if (isNotFound(e) && current.peek()?.id === id) await noteGone(current.peek()!);
    return;
  }
  const mine = current.peek();
  if (!mine || mine.id !== id) return;
  // Moved elsewhere (the assistant, the tree): the folder follows, whatever
  // you're typing; moving doesn't touch the text.
  if (fresh.folder !== mine.folder || fresh.icon !== mine.icon) {
    current.value = { ...mine, folder: fresh.folder, icon: fresh.icon } as notes.Note;
  }
  if (fresh.updatedAt === mine.updatedAt || saveState.peek() !== 'saved') return; // our own save, or unsaved typing wins
  batch(() => {
    current.value = fresh;
    title.value = fresh.title;
  });
  replaceBody?.(fresh.body);
}

export function markDirty() {
  if (sealed.peek()) return; // behind the lock screen there's nothing of the note to change, or to save over it
  version++;
  saveState.value = 'pending';
  clearTimeout(timer);
  timer = window.setTimeout(flush, SAVE_DELAY);
}

export function setTitle(t: string) {
  if (sealed.peek()) return;
  title.value = t;
  markDirty();
}

/** Persist pending edits now. Safe to call any time; saves run in order. */
export function flush(): Promise<void> {
  clearTimeout(timer);
  chain = chain.then(saveOnce);
  return chain;
}

async function saveOnce() {
  const note = current.peek();
  if (!note || saveState.peek() === 'saved') return;
  if (note.locked && !note.open) return; // locked again before this was saved: it's saved once unlocked
  const v = version;
  const body = getBody ? getBody() : note.body;
  saveState.value = 'saving';
  try {
    note.updatedAt = await Notes.Save(note.id, title.peek(), body);
    note.body = body;
    note.title = title.peek();
    failures = 0;
    if (version === v) saveState.value = 'saved';
    else timer = window.setTimeout(flush, SAVE_DELAY); // edited while saving
  } catch (e) {
    if (isNotFound(e)) return void noteGone(note); // deleted while open
    // Keep the edits in memory and retry with backoff; never drop work.
    failures++;
    saveState.value = 'error';
    timer = window.setTimeout(flush, Math.min(30_000, 1000 * 2 ** failures));
  }
}

window.addEventListener('blur', () => void flush());
document.addEventListener('visibilitychange', () => void flush());

/**
 * Show the open note afresh: it was locked or unlocked, so its text and files
 * are others now, and undo mustn't reach back across that. If it was locked
 * with typing still unsaved (rare: that's saved within a second), the typing
 * stays in the editor, behind the lock screen, and is saved after unlocking.
 */
export async function reloadCurrent() {
  await chain;
  const mine = current.peek();
  if (!mine) return;
  let fresh: notes.Note;
  try {
    fresh = await Notes.Get(mine.id);
  } catch (e) {
    return toast(message(e));
  }
  if (current.peek()?.id !== mine.id) return;
  if (saveState.peek() !== 'saved') {
    current.value = { ...current.peek()!, locked: fresh.locked, open: fresh.open } as notes.Note;
    if (!fresh.locked || fresh.open) void flush();
    return;
  }
  batch(() => {
    current.value = fresh;
    title.value = fresh.title;
    reloads.value++;
  });
}

function show(n: notes.Note, filed: schedule.Context | null = null) {
  batch(() => {
    current.value = n;
    title.value = n.title;
    saveState.value = 'saved';
    filedBy.value = filed;
  });
  go('note');
  void refreshGuess();
}

export async function openNote(id: string) {
  if (current.peek()?.id === id) return go('note');
  await flush();
  try {
    show(await Notes.Get(id));
  } catch (e) {
    toast(message(e));
  }
}

/** New note. With a folder it goes straight there; otherwise it's filed by context. */
export async function newNote(folder?: string) {
  await flush();
  if (folder !== undefined) {
    try {
      show(await Notes.CreateIn(folder));
    } catch (e) {
      toast(message(e));
    }
    return;
  }
  try {
    const { note, filedBy: ctx, newFolder } = await Notes.Create();
    show(note, ctx ?? null);
    if (ctx) {
      toast(`Filed in ${pretty(ctx.folder)}`, {
        tone: 'state',
        icon: 'folder',
        action: {
          label: 'Undo',
          // Unfile it, and remove the folder if filing is what created it.
          run: () =>
            void moveCurrent('').then(async () => {
              if (newFolder) await Notes.DeleteFolder(newFolder);
            }),
        },
      });
    }
  } catch (e) {
    toast(message(e));
  }
}

export async function moveCurrent(folder: string) {
  const n = current.peek();
  if (!n) return;
  try {
    await Notes.Move(n.id, folder);
    batch(() => {
      current.value = { ...n, folder } as notes.Note;
      if (!folder) {
        filedBy.value = null;
        declineSuggestion(n.id); // unfiled on purpose: don't offer it straight back
      }
    });
  } catch (e) {
    toast(message(e));
  }
}

/**
 * After the open note is deleted: the session reopens the note you had open
 * before it (state/session.ts). Until that's wired, nothing is open.
 */
let afterClose: () => Promise<void> = async () => {
  current.value = null;
};
export function whenClosed(fn: () => Promise<void>) {
  afterClose = fn;
}
export const closeAndGoBack = () => afterClose();

/** Soft delete with an undo instead of a confirmation dialog. */
export async function deleteCurrent() {
  const n = current.peek();
  if (!n) return;
  await flush();
  try {
    await deleteHere([n.id], async () => {
      await Notes.Delete(n.id);
      toast(`Deleted “${n.title || 'Untitled'}”`, {
        action: { label: 'Undo', run: () => void Notes.Restore(n.id).then(() => openNote(n.id)) },
      });
      await afterClose();
    });
  } catch (e) {
    toast(message(e));
  }
}

const isNotFound = (e: unknown) => /not found/i.test(message(e));

/**
 * The open note was deleted somewhere else. Close it and offer Undo, unless
 * there's unsaved typing in it: then it's restored, so no work is lost.
 */
async function noteGone(n: notes.Note) {
  const name = `“${title.peek() || n.title || 'Untitled'}”`;
  if (saveState.peek() !== 'saved') {
    try {
      await Notes.Restore(n.id);
      failures = 0;
      void flush();
      toast(`${name} was deleted, but you had unsaved changes in it, so it was kept.`);
    } catch (e) {
      toast(message(e));
    }
    return;
  }
  clearTimeout(timer);
  toast(`${name} was deleted`, { action: { label: 'Undo', run: () => void Notes.Restore(n.id).then(() => openNote(n.id)) } });
  await afterClose();
}

/** Open the most recent note; with none, nothing is open (the empty screen). */
export async function openLatest() {
  const recent = await Notes.Recent(1);
  if (recent?.length) {
    current.value = null;
    await openNote(recent[0].id);
  } else {
    current.value = null;
  }
}
