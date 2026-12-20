// The file tree: folders (nested by path, "School/Data Structures") and the
// notes in them. Loaded once, then refreshed whenever notes change anywhere.
import { computed, effect, signal } from '@preact/signals';
import { Notes, Vault, message, on, type notes } from '../lib/api';
import { confirmWith, toast } from './feedback';
import { deleteHere, deleteOpen, flush, leaveDeleted } from './notes';
import type { NotePane } from './notePane';
import { focused, panes, showing } from './split';

export type FolderNode = { path: string; name: string; folders: FolderNode[]; notes: notes.Summary[] };

export const sidebarOpen = signal(read('sidebar', true));
export const expanded = signal<Set<string>>(new Set(read<string[]>('expanded', [])));
const folders = signal<notes.Folder[]>([]);
const list = signal<notes.Summary[]>([]);

/** The whole tree; root holds top-level folders and unfiled notes. */
export const tree = computed(() => build(folders.value, list.value));

/** Folder colour overrides by path ("" entries mean automatic). */
export const folderOverrides = computed(() => new Map(folders.value.map((f) => [f.name, f.color])));

/** Notes whose text is encrypted: the assistant can't be asked about them. */
export const lockedIds = computed(() => new Set(list.value.filter((n) => n.locked).map((n) => n.id)));

/** Live note titles by id (null until the first load), e.g. for @mentions. */
export const titles = computed(() => (loaded.value ? new Map(list.value.map((n) => [n.id, n.title])) : null));
const loaded = signal(false);

export async function reloadTree() {
  try {
    const [f, l, real] = await Promise.all([Notes.Folders(), Notes.Recent(5000), Vault.Titles()]);
    folders.value = f ?? [];
    // Locked notes get their real titles while they're unlocked.
    list.value = (l ?? []).map((n) => (n.locked && n.id in real ? ({ ...n, title: real[n.id] } as notes.Summary) : n));
    loaded.value = true;
  } catch (e) {
    toast(message(e));
  }
}

// Opening a note expands the folders leading to it, so it's visible in the
// tree. Only opening: going back to a pane leaves folders as you put them.
const shown = new WeakMap<NotePane, string>();
effect(() => {
  const pane = focused.value;
  const n = pane.note.value;
  if (!n || n.id === shown.get(pane)) return;
  shown.set(pane, n.id);
  const missing = ancestors(n.folder).filter((p) => !expanded.peek().has(p));
  if (missing.length) {
    const next = new Set(expanded.peek());
    missing.forEach((p) => next.add(p));
    expanded.value = next;
    write('expanded', [...next]);
  }
});

let pending: number | undefined;
on('notes:changed', () => {
  clearTimeout(pending);
  pending = window.setTimeout(() => void reloadTree(), 250); // saves arrive in bursts
});

export function toggleSidebar() {
  sidebarOpen.value = !sidebarOpen.value;
  write('sidebar', sidebarOpen.value);
}

export function setExpanded(path: string, open: boolean) {
  const next = new Set(expanded.value);
  if (open) next.add(path);
  else next.delete(path);
  expanded.value = next;
  write('expanded', [...next]);
}

export function collapseAll() {
  expanded.value = new Set();
  write('expanded', []);
}

/** Open the sidebar with a folder and its ancestors expanded. */
export function revealFolder(path: string) {
  const next = new Set(expanded.value);
  ancestors(path).forEach((p) => next.add(p));
  expanded.value = next;
  write('expanded', [...next]);
  if (!sidebarOpen.value) toggleSidebar();
}

/** "a/b/c" → ["a", "a/b", "a/b/c"]. */
export function ancestors(path: string): string[] {
  const segs = path ? path.split('/') : [];
  return segs.map((_, i) => segs.slice(0, i + 1).join('/'));
}

export const baseName = (path: string) => path.slice(path.lastIndexOf('/') + 1);
export const parentOf = (path: string) => (path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '');

function build(fs: notes.Folder[], ns: notes.Summary[]): FolderNode {
  const root: FolderNode = { path: '', name: '', folders: [], notes: [] };
  const byPath = new Map<string, FolderNode>([['', root]]);
  const node = (path: string): FolderNode => {
    let n = byPath.get(path);
    if (!n) {
      n = { path, name: baseName(path), folders: [], notes: [] };
      byPath.set(path, n);
      node(parentOf(path)).folders.push(n);
    }
    return n;
  };
  fs.forEach((f) => node(f.name));
  ns.forEach((n) => node(n.folder).notes.push(n));
  const byName = (a: string, b: string) => a.localeCompare(b, undefined, { sensitivity: 'base', numeric: true });
  byPath.forEach((n) => {
    n.folders.sort((a, b) => byName(a.name, b.name));
    n.notes.sort((a, b) => (!a.title !== !b.title ? (a.title ? -1 : 1) : byName(a.title, b.title)));
  });
  return root;
}

// Layout preferences are per device; losing them is harmless.
function read<T>(key: string, fallback: T): T {
  try {
    const v = localStorage.getItem(`thynote.${key}`);
    return v == null ? fallback : (JSON.parse(v) as T);
  } catch {
    return fallback;
  }
}
function write(key: string, v: unknown) {
  try {
    localStorage.setItem(`thynote.${key}`, JSON.stringify(v));
  } catch {
    /* storage unavailable: preference just won't persist */
  }
}

// Actions ---------------------------------------------------------------

/** Re-point the open notes when their folder (or an ancestor) moves. */
function followFolder(from: string, to: string) {
  for (const pane of panes.peek()) {
    const folder = pane.note.peek()?.folder ?? '';
    if (folder === from || folder.startsWith(from + '/')) pane.patch({ folder: to + folder.slice(from.length) });
  }
}

async function attempt(fn: () => Promise<unknown>): Promise<boolean> {
  try {
    await fn();
    await reloadTree();
    return true;
  } catch (e) {
    toast(message(e));
    return false;
  }
}

export async function moveNote(id: string, folder: string) {
  if (await attempt(() => Notes.Move(id, folder))) {
    showing(id)?.patch({ folder });
    if (folder) revealFolder(folder);
  }
}

export async function createFolder(path: string) {
  if (await attempt(() => Notes.CreateFolder(path))) revealFolder(path);
}

/** Rename or move a folder (with everything inside). */
export async function moveFolder(from: string, to: string) {
  if (!to || to === from) return;
  if (to.toLowerCase().startsWith(from.toLowerCase() + '/')) return toast("A folder can't go inside itself");
  if (!(await attempt(() => Notes.RenameFolder(from, to)))) return;
  followFolder(from, to);
  // Keep expanded folders expanded under their new path.
  const next = new Set<string>();
  expanded.value.forEach((p) => next.add(p === from || p.startsWith(from + '/') ? to + p.slice(from.length) : p));
  expanded.value = next;
  revealFolder(to);
}

export async function deleteFolder(path: string) {
  const where = parentOf(path) ? `moved to ${baseName(parentOf(path))}` : 'kept as unfiled notes';
  // Everything inside it, not just what the filter shows in the tree.
  const inside = list.peek().filter((n) => n.folder === path || n.folder.startsWith(path + '/'));
  const what = inside.length === 1 ? 'the note' : `the ${inside.length} notes`;
  const { ok, option: notesToo } = await confirmWith(
    `Delete “${baseName(path)}”?`,
    'Delete folder',
    inside.length ? `Its notes stay, ${where}.` : undefined,
    inside.length ? { label: `Also delete ${what} in it`, body: `${inside.length === 1 ? 'Its note goes' : 'Its notes go'} to the trash, where you can still restore them one by one.` } : undefined,
  );
  if (!ok) return;
  if (notesToo) return deleteFolderAndNotes(path, inside.map((n) => n.id));
  if (await attempt(() => Notes.DeleteFolder(path))) followFolder(path, parentOf(path));
}

/** The folder, its subfolders and their notes, with one Undo for all of it. */
async function deleteFolderAndNotes(path: string, ids: string[]) {
  await flush();
  await deleteHere(ids, async () => {
    let gone: notes.DeletedFolder | undefined;
    if (!(await attempt(async () => (gone = await Notes.DeleteFolderAndNotes(path)))) || !gone) return;
    const back = gone;
    const n = back.notes?.length ?? 0;
    toast(`Deleted “${baseName(path)}” and ${n} ${n === 1 ? 'note' : 'notes'}`, {
      action: { label: 'Undo', run: () => void attempt(() => Notes.RestoreFolder(back)) },
    });
    await leaveDeleted((back.notes ?? []).map((x) => x.id));
  });
}

export async function deleteNote(n: notes.Summary) {
  const pane = showing(n.id);
  if (pane) return deleteOpen(pane);
  await attempt(() => Notes.Delete(n.id));
  toast(`Deleted “${n.title || 'Untitled'}”`, {
    action: { label: 'Undo', run: () => void Notes.Restore(n.id).then(reloadTree) },
  });
}
