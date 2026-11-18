// The trash: deleted notes, kept for a while before housekeeping removes
// them for good. The sidebar shows a Trash entry only when it holds something.
import { signal } from '@preact/signals';
import { Notes, message, on, type notes } from '../lib/api';
import { say } from '../lib/decim';
import { confirm, toast } from './feedback';
import { openNote } from './notes';
import { reloadTree } from './tree';

export const trash = signal<notes.Trashed[]>([]);
export const trashDays = signal(30);

let pending: Promise<void> | null = null;
export function reloadTrash(): Promise<void> {
  pending ??= Notes.Trash()
    .then((l) => void (trash.value = l ?? []))
    .catch(() => {})
    .finally(() => (pending = null));
  return pending;
}

void Notes.TrashDays().then((d) => (trashDays.value = d)).catch(() => {});
void reloadTrash();
// Deleting, restoring and purging all announce a note change.
on('notes:changed', () => void reloadTrash());

export const untitled = (t: notes.Trashed) => t.title || 'Untitled';

export async function restore(t: notes.Trashed) {
  try {
    await Notes.Restore(t.id);
    void reloadTree();
    toast(`Restored “${untitled(t)}”`, { icon: 'undo', action: { label: 'Open', run: () => void openNote(t.id) } });
  } catch (e) {
    toast(message(e));
  }
}

export async function deleteForever(t: notes.Trashed) {
  const ok = await confirm(`Delete “${untitled(t)}” for good?`, 'Delete forever', "This can't be undone.");
  if (!ok) return;
  try {
    await Notes.DeleteForever(t.id);
  } catch (e) {
    toast(message(e));
  }
}

export async function emptyTrash() {
  const n = trash.value.length;
  const ok = await confirm(`Delete ${n === 1 ? 'this note' : `all ${n} notes`} for good?`, 'Empty trash', "This can't be undone.");
  if (!ok) return;
  try {
    await Notes.EmptyTrash();
    toast(say('trashEmpty'));
  } catch (e) {
    toast(message(e));
  }
}
