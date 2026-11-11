// The open note and its save lifecycle. The editor owns the document; this
// module only asks for the body when it's actually time to save, so typing
// never serialises the document or re-renders anything.
import { batch, signal } from '@preact/signals';
import { Notes, message, type notes, type schedule } from '../lib/api';
import { toast } from './feedback';
import { go } from './ui';

export type SaveState = 'saved' | 'pending' | 'saving' | 'error';

export const current = signal<notes.Note | null>(null);
export const title = signal('');
export const saveState = signal<SaveState>('saved');
/** Set when a new note was filed automatically from the schedule. */
export const filedBy = signal<schedule.Context | null>(null);
/** Offer to file an unfiled note into the current context. */
export const suggestion = signal<schedule.Context | null>(null);

const SAVE_DELAY = 600;
let getBody: (() => string) | null = null;
let timer: number | undefined;
let version = 0; // bumps on every edit
let chain: Promise<void> = Promise.resolve();
let failures = 0;

/** The editor registers how to read its document. */
export function attachBody(fn: (() => string) | null) {
  getBody = fn;
}

export function markDirty() {
  version++;
  saveState.value = 'pending';
  clearTimeout(timer);
  timer = window.setTimeout(flush, SAVE_DELAY);
}

export function setTitle(t: string) {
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
  } catch {
    // Keep the edits in memory and retry with backoff; never drop work.
    failures++;
    saveState.value = 'error';
    timer = window.setTimeout(flush, Math.min(30_000, 1000 * 2 ** failures));
  }
}

window.addEventListener('blur', () => void flush());
document.addEventListener('visibilitychange', () => void flush());

function show(n: notes.Note, filed: schedule.Context | null = null) {
  batch(() => {
    current.value = n;
    title.value = n.title;
    saveState.value = 'saved';
    filedBy.value = filed;
    suggestion.value = null;
  });
  go('note');
}

export async function openNote(id: string) {
  if (current.peek()?.id === id) return go('note');
  await flush();
  try {
    show(await Notes.Get(id));
    suggestion.value = await Notes.Suggestion(id);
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
    const { note, filedBy: ctx } = await Notes.Create();
    show(note, ctx ?? null);
    if (ctx) {
      toast(`Filed in ${ctx.folder}`, {
        tone: 'state',
        action: { label: 'Undo', run: () => void moveCurrent('') },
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
      suggestion.value = null;
      if (!folder) filedBy.value = null;
    });
  } catch (e) {
    toast(message(e));
  }
}

/** Soft delete with an undo instead of a confirmation dialog. */
export async function deleteCurrent() {
  const n = current.peek();
  if (!n) return;
  await flush();
  try {
    await Notes.Delete(n.id);
    toast(`Deleted “${n.title || 'Untitled'}”`, {
      action: { label: 'Undo', run: () => void Notes.Restore(n.id).then(() => openNote(n.id)) },
    });
    await openLatest();
  } catch (e) {
    toast(message(e));
  }
}

/** Open the most recent note, or start a fresh one. */
export async function openLatest() {
  const recent = await Notes.Recent(1);
  if (recent?.length) {
    current.value = null;
    await openNote(recent[0].id);
  } else {
    await newNote();
  }
}
