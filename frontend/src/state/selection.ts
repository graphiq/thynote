// Selecting several notes in the tree, the usual way: Ctrl/⌘+click to add
// or remove one, Shift+click for a range, plain click to open and clear.
import { signal } from '@preact/signals';
import { Notes, message } from '../lib/api';
import { ASSISTANT } from '../lib/assistant';
import { pretty } from '../lib/format';
import { composerDraft } from './agent';
import { toast } from './feedback';
import { closeAndGoBack, current, deleteHere, flush } from './notes';
import { lockedIds, reloadTree, titles } from './tree';
import { agentOpen } from './ui';

export const selected = signal<Set<string>>(new Set());
let anchor: string | null = null; // where a Shift+click range starts

export function clearSelection() {
  if (selected.peek().size) selected.value = new Set();
}

/** Note ids in the order the tree shows them right now (respects collapse and filter). */
function visibleOrder(): string[] {
  return [...document.querySelectorAll<HTMLElement>('.tree-note[data-id]')].map((el) => el.dataset.id!);
}

/**
 * Handle a click on a note row. Returns true when it was a selection
 * gesture (the caller shouldn't open the note).
 */
export function clickNote(e: MouseEvent, id: string): boolean {
  const toggle = e.ctrlKey || e.metaKey;
  if (e.shiftKey) {
    const order = visibleOrder();
    const from = order.indexOf(anchor ?? current.peek()?.id ?? id);
    const to = order.indexOf(id);
    const range = order.slice(Math.min(from < 0 ? to : from, to), Math.max(from, to) + 1);
    selected.value = new Set(toggle ? [...selected.peek(), ...range] : range);
    return true;
  }
  if (toggle) {
    // Like a file explorer: the open note is part of the selection you start.
    const next = new Set(selected.peek());
    const open = current.peek()?.id;
    if (next.size === 0 && open && open !== id && visibleOrder().includes(open)) next.add(open);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    selected.value = next;
    anchor = id;
    return true;
  }
  clearSelection();
  anchor = id;
  return false;
}

const plural = (n: number) => `${n} ${n === 1 ? 'note' : 'notes'}`;

export async function moveNotes(ids: string[], folder: string) {
  try {
    for (const id of ids) await Notes.Move(id, folder);
    toast(folder ? `Moved ${plural(ids.length)} to ${pretty(folder)}` : `Moved ${plural(ids.length)} to the top level`, { tone: 'state', icon: 'folder' });
  } catch (e) {
    toast(message(e));
  }
  clearSelection();
  await reloadTree();
}

/** Delete several notes with one Undo for all of them. */
export async function deleteNotes(ids: string[]) {
  const openWasDeleted = ids.includes(current.peek()?.id ?? '');
  if (openWasDeleted) await flush();
  await deleteHere(ids, async () => {
    try {
      for (const id of ids) await Notes.Delete(id);
    } catch (e) {
      toast(message(e));
    }
    clearSelection();
    await reloadTree();
    toast(`Deleted ${plural(ids.length)}`, {
      action: {
        label: 'Undo',
        run: () => void Promise.all(ids.map((id) => Notes.Restore(id))).then(reloadTree),
      },
    });
    if (openWasDeleted) await closeAndGoBack();
  });
}

/** Open the assistant with these notes already @mentioned. */
export function askAbout(ids: string[]) {
  const map = titles.peek();
  ids = ids.filter((id) => !lockedIds.peek().has(id)); // their titles are private too
  if (!ids.length) return toast(`${ASSISTANT} can't read locked notes`);
  const notes = ids.map((id) => ({ id, title: map?.get(id) || 'Untitled' }));
  composerDraft.value = { text: notes.map((n) => `@${n.title}`).join(' ') + ' ', notes };
  agentOpen.value = true;
  clearSelection();
}
