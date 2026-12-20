// One pane: the note open in it, its unsaved typing and its history. All of
// it belongs to the pane, so a save can only ever write the pane's own note,
// whichever pane you've moved to meanwhile.
//
// The editor owns the document; a pane only asks for the body when it's
// actually time to save, so typing never serialises the document or
// re-renders anything.
import { batch, computed, signal } from '@preact/signals';
import type { Editor } from '@tiptap/core';
import { Notes, Search, message, type notes, type schedule } from '../lib/api';
import { activeContext } from './context';
import { toast } from './feedback';

export type SaveState = 'saved' | 'pending' | 'saving' | 'error';
export type Offer = { folder: string; why: 'schedule' | 'content'; context?: string };

const SAVE_DELAY = 600;
const HISTORY_LIMIT = 50;

/** Notes the user chose to keep unfiled this session (undo, remove, dismiss). */
const declined = signal<Set<string>>(new Set());

/** Keep this note unfiled; stop offering. */
export function declineSuggestion(id: string) {
  declined.value = new Set(declined.peek()).add(id);
}

export const isNotFound = (e: unknown) => /not found/i.test(message(e));

/** Add to the end of a history stack, without repeating the note already there. */
export const pushed = (stack: string[], id: string) => (stack[stack.length - 1] === id ? stack : [...stack, id]).slice(-HISTORY_LIMIT);

let nextId = 1;

export class NotePane {
  readonly id = `pane-${nextId++}`;

  readonly note = signal<notes.Note | null>(null);
  readonly title = signal('');
  readonly saveState = signal<SaveState>('saved');
  /** Set when a new note was filed automatically from the schedule. */
  readonly filedBy = signal<schedule.Context | null>(null);
  /** Goes up when the editor must load the note again from scratch (reload). */
  readonly reloads = signal(0);
  /** The pane's live editor, while it's on screen. */
  readonly editor = signal<Editor | null>(null);

  /** Notes open here before this one, and those stepped back from (state/session.ts). */
  readonly back = signal<string[]>([]);
  readonly forward = signal<string[]>([]);

  /** The note is locked: its text isn't here, and only the lock screen can be shown. */
  readonly sealed = computed(() => !!this.note.value?.locked && !this.note.value.open);

  /** A folder guessed from what the note is about (local vectors, no tokens). */
  private readonly guess = signal<{ noteId: string; folder: string } | null>(null);

  /**
   * Offer to file the note if it's unfiled. What you're doing now (schedule)
   * comes first; otherwise what the note is about. Live: it appears however
   * the note was made, as soon as a block starts or the note says enough,
   * unless the user already said no for this note.
   */
  readonly suggestion = computed<Offer | null>(() => {
    const n = this.note.value;
    if (!n || n.folder || declined.value.has(n.id)) return null;
    const ctx = activeContext.value;
    if (ctx) return { folder: ctx.folder, why: 'schedule', context: ctx.title };
    const g = this.guess.value;
    return g && g.noteId === n.id ? { folder: g.folder, why: 'content' } : null;
  });

  /** The note on its way in: already this pane's, so no other pane opens it too. */
  private arriving: string | null = null;

  private readBody: (() => string) | null = null;
  private replaceBody: ((body: string) => void) | null = null;
  private timer: number | undefined;
  private version = 0; // bumps on every edit
  private chain: Promise<void> = Promise.resolve();
  private failures = 0;

  /** onGone: the note was deleted somewhere else, with nothing unsaved in it. */
  constructor(private readonly onGone: (pane: NotePane) => Promise<void>) {}

  /** Whether this pane shows the note, or is about to. */
  holds(id: string): boolean {
    return this.note.peek()?.id === id || this.arriving === id;
  }

  /** No note here, and none on its way. */
  isEmpty(): boolean {
    return !this.note.peek() && !this.arriving;
  }

  // ---------- opening ----------

  /**
   * Open a note here, once what was typed in the last one is saved. False if
   * it couldn't be, or if another note was asked for since. `step` is moving
   * through the history, which doesn't add to it.
   */
  async open(id: string, step = false): Promise<boolean> {
    this.arriving = id;
    try {
      const note = await Notes.Get(id);
      if (!(await this.settle()) || this.arriving !== id) return false;
      this.show(note, null, step);
      return true;
    } catch (e) {
      toast(message(e));
      return false;
    } finally {
      if (this.arriving === id) this.arriving = null;
    }
  }

  /** Show a note that's already loaded. */
  show(n: notes.Note, filed: schedule.Context | null = null, step = false) {
    const from = this.note.peek()?.id;
    this.arriving = null;
    batch(() => {
      if (from && from !== n.id && !step) {
        this.back.value = pushed(this.back.peek(), from);
        this.forward.value = [];
      }
      this.note.value = n;
      this.title.value = n.title;
      this.saveState.value = 'saved';
      this.filedBy.value = filed;
    });
    void this.refreshGuess();
  }

  /** Show no note. */
  clear() {
    this.arriving = null;
    this.note.value = null;
  }

  /** The note's folder or icon changed. Moving doesn't touch the text, so it's safe while typing. */
  patch(fields: Partial<Pick<notes.Note, 'folder' | 'icon'>>) {
    const n = this.note.peek();
    if (n) this.note.value = { ...n, ...fields } as notes.Note;
  }

  async refreshGuess() {
    const n = this.note.peek();
    if (!n || n.folder) {
      this.guess.value = null;
      return;
    }
    const g = await Search.SuggestFolder(n.id).catch(() => null);
    if (this.note.peek()?.id === n.id) this.guess.value = g ? { noteId: n.id, folder: g.folder } : null;
  }

  // ---------- saving ----------

  /** The editor registers how to read its document, and how to replace it. */
  attachBody(read: (() => string) | null, replace: ((body: string) => void) | null = null) {
    this.readBody = read;
    this.replaceBody = replace;
  }

  markDirty() {
    if (this.sealed.peek()) return; // behind the lock screen there's nothing of the note to change, or to save over it
    this.version++;
    this.saveState.value = 'pending';
    clearTimeout(this.timer);
    this.timer = window.setTimeout(this.flush, SAVE_DELAY);
  }

  setTitle(t: string) {
    if (this.sealed.peek()) return;
    this.title.value = t;
    this.markDirty();
  }

  /** Persist pending edits now. Safe to call any time; saves run in order. */
  flush = (): Promise<void> => {
    clearTimeout(this.timer);
    this.chain = this.chain.then(() => this.saveOnce());
    return this.chain;
  };

  /**
   * Save everything before the note is left. False if it can't be saved: the
   * note then stays where it is, because leaving it would lose the typing.
   */
  async settle(): Promise<boolean> {
    do await this.flush();
    while (this.saveState.peek() === 'pending' && !this.sealed.peek()); // typed during the save
    if (this.saveState.peek() !== 'error') return true;
    toast(`“${this.title.peek() || 'Untitled'}” isn't saved yet, so it stays open. Trying again.`);
    return false;
  }

  private async saveOnce() {
    const note = this.note.peek();
    if (!note || this.saveState.peek() === 'saved') return;
    if (note.locked && !note.open) return; // locked again before this was saved: it's saved once unlocked
    const v = this.version;
    const body = this.readBody ? this.readBody() : note.body;
    const title = this.title.peek();
    this.saveState.value = 'saving';
    try {
      const updatedAt = await Notes.Save(note.id, title, body);
      Object.assign(note, { updatedAt, body, title });
      const now = this.note.peek(); // moved to another folder meanwhile: a copy took its place
      if (now && now !== note && now.id === note.id) Object.assign(now, { updatedAt, body, title });
      this.failures = 0;
      if (this.version === v) this.saveState.value = 'saved';
      else this.timer = window.setTimeout(this.flush, SAVE_DELAY); // edited while saving
    } catch (e) {
      if (isNotFound(e)) return this.gone(note); // deleted while open
      // Keep the edits in memory and retry with backoff; never drop work.
      this.failures++;
      this.saveState.value = 'error';
      this.timer = window.setTimeout(this.flush, Math.min(30_000, 1000 * 2 ** this.failures));
    }
  }

  // ---------- changes from elsewhere ----------

  /**
   * The note changed elsewhere: a task ticked in the task list, the assistant
   * appending to it. Show the new version, unless there's unsaved typing
   * (then the user's version is saved and wins).
   */
  async follow(id: string) {
    await this.chain; // let our own in-flight save land first
    let fresh: notes.Note;
    try {
      fresh = await Notes.Get(id);
    } catch (e) {
      // Deleted elsewhere (the assistant, another window): don't leave it open.
      const mine = this.note.peek();
      if (isNotFound(e) && mine?.id === id) await this.gone(mine);
      return;
    }
    const mine = this.note.peek();
    if (!mine || mine.id !== id) return;
    // Moved elsewhere (the assistant, the tree): the folder follows, whatever
    // you're typing; moving doesn't touch the text.
    if (fresh.folder !== mine.folder || fresh.icon !== mine.icon) this.patch({ folder: fresh.folder, icon: fresh.icon });
    if (fresh.updatedAt === mine.updatedAt || this.saveState.peek() !== 'saved') return; // our own save, or unsaved typing wins
    batch(() => {
      this.note.value = fresh;
      this.title.value = fresh.title;
    });
    this.replaceBody?.(fresh.body);
  }

  /**
   * Show the note afresh: it was locked or unlocked, so its text and files
   * are others now, and undo mustn't reach back across that. If it was locked
   * with typing still unsaved (rare: that's saved within a second), the typing
   * stays in the editor, behind the lock screen, and is saved after unlocking.
   */
  async reload() {
    await this.chain;
    const mine = this.note.peek();
    if (!mine) return;
    let fresh: notes.Note;
    try {
      fresh = await Notes.Get(mine.id);
    } catch (e) {
      return toast(message(e));
    }
    const now = this.note.peek();
    if (now?.id !== mine.id) return;
    if (this.saveState.peek() !== 'saved') {
      this.note.value = { ...now, locked: fresh.locked, open: fresh.open } as notes.Note;
      if (!fresh.locked || fresh.open) void this.flush();
      return;
    }
    batch(() => {
      this.note.value = fresh;
      this.title.value = fresh.title;
      this.reloads.value++;
    });
  }

  /**
   * The note was deleted somewhere else. Close it, unless there's unsaved
   * typing in it: then it's restored, so no work is lost.
   */
  private async gone(n: notes.Note) {
    if (this.saveState.peek() === 'saved') {
      clearTimeout(this.timer);
      return this.onGone(this);
    }
    try {
      await Notes.Restore(n.id);
      this.failures = 0;
      this.saveState.value = 'pending';
      void this.flush();
      toast(`“${this.title.peek() || n.title || 'Untitled'}” was deleted, but you had unsaved changes in it, so it was kept.`);
    } catch (e) {
      toast(message(e));
    }
  }
}
