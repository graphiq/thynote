// Keyboard use of the note tree, following the usual tree pattern:
// the tree is one Tab stop (the last focused row), arrows move between
// rows, Right opens a folder or steps into it, Left closes it or steps out
// to its parent folder, Home/End jump to the ends.
import { signal } from '@preact/signals';
import { arrowNav } from '../../lib/a11y';
import { setExpanded } from '../../state/tree';

/** Key of the row that takes Tab focus ("f:path" or "n:id"). */
export const rover = signal('');

const ROW = '.tree-row[data-key]';

/** Props shared by folder and note rows for focus handling. */
export const rowFocus = (key: string) => ({
  'data-key': key,
  tabIndex: rover.value === key ? 0 : -1,
  onFocus: () => rover.value !== key && (rover.value = key),
});

/** Make sure some visible row is the Tab stop (after filtering, collapsing, deleting). */
export function keepRover(tree: HTMLElement | null, preferred: string) {
  if (!tree) return;
  if (rover.peek() && tree.querySelector(`${ROW}[data-key="${CSS.escape(rover.peek())}"]`)) return;
  const pick = (preferred && tree.querySelector<HTMLElement>(`${ROW}[data-key="${CSS.escape(preferred)}"]`)) || tree.querySelector<HTMLElement>(ROW);
  rover.value = pick?.dataset.key ?? '';
}

export function onTreeKey(e: KeyboardEvent, tree: HTMLElement) {
  const row = (e.target as HTMLElement).closest<HTMLElement>(ROW);
  if (!row || e.target !== row) return; // typing in a rename field, or on a row's button
  if (arrowNav(e, tree, ROW)) return;

  const path = row.dataset.path;
  const open = row.getAttribute('aria-expanded') === 'true';
  if (e.key === 'ArrowRight' && path !== undefined) {
    e.preventDefault();
    if (!open) setExpanded(path, true);
    else row.parentElement?.querySelector<HTMLElement>(`:scope > .tree-children ${ROW}`)?.focus();
  } else if (e.key === 'ArrowLeft') {
    e.preventDefault();
    if (path !== undefined && open) return setExpanded(path, false);
    // Step out: the folder whose children contain this row.
    const group = (path !== undefined ? row.parentElement!.parentElement : row)?.closest('.tree-group');
    group?.querySelector<HTMLElement>(`:scope > ${ROW}`)?.focus();
  }
}
