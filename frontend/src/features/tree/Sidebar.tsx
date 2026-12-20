import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { current, newNote } from '../../state/notes';
import { collapseAll, reloadTree, sidebarOpen, tree, type FolderNode } from '../../state/tree';
import { askAbout, clearSelection, selected } from '../../state/selection';
import { go, view } from '../../state/ui';
import { trash } from '../../state/trash';
import { onEscape } from '../../lib/keys';
import { usePresence } from '../../lib/presence';
import { Icon } from '../../ui/Icon';
import { PaneResizer } from '../../ui/PaneResizer';
import { drop, editing } from './dnd';
import { keepRover, onTreeKey } from './keys';
import { Children } from './TreeRows';
import './tree.css';
import { ASSISTANT } from '../../lib/assistant';

export function Sidebar() {
  const open = sidebarOpen.value;
  const { mounted, leaving } = usePresence(open, 260);
  // Open from last time: it's simply there when the app starts.
  const still = useRef(open);
  if (!open) still.current = false;
  return mounted ? <Panel leaving={leaving} still={still.current} /> : null;
}

function Panel({ leaving, still }: { leaving: boolean; still: boolean }) {
  const [query, setQuery] = useState('');
  const [over, setOver] = useState(false);
  useEffect(() => void reloadTree(), []);
  const count = selected.value.size;
  useEffect(() => (count ? onEscape(clearSelection) : undefined), [count > 0]);

  const q = query.trim().toLowerCase();
  const root = useMemo(() => (q ? prune(tree.value, q) : tree.value), [tree.value, q]);
  const empty = !root || (root.folders.length === 0 && root.notes.length === 0);
  const treeRef = useRef<HTMLDivElement>(null);
  // After any change, some visible row must be the tree's Tab stop.
  useEffect(() => keepRover(treeRef.current, current.value ? `n:${current.value.id}` : ''));

  return (
    <aside class="sidebar" data-leaving={leaving} data-still={still} aria-label="Notes and folders" inert={leaving}>
      <div class="sidebar-head">
        <label class="tree-filter">
          <Icon name="search" size={14} />
          <input
            placeholder="Filter"
            aria-label="Filter notes and folders"
            dir="auto"
            value={query}
            onInput={(e) => setQuery(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape' && query) {
                e.stopPropagation();
                setQuery('');
              }
            }}
          />
        </label>
        <button class="icon-btn" title="New note (filed by what you're doing now)" onClick={() => void newNote()}>
          <Icon name="write" size={16} />
        </button>
        <button class="icon-btn" title="New folder" onClick={() => (editing.value = { kind: 'new', parent: '' })}>
          <Icon name="folderPlus" size={16} />
        </button>
        <button class="icon-btn" title="Collapse all" onClick={collapseAll}>
          <Icon name="collapse" size={15} />
        </button>
      </div>

      {/* Dropping on empty space moves things to the top level. */}
      <div
        class="tree"
        ref={treeRef}
        role="tree"
        aria-label="Notes"
        aria-multiselectable="true"
        onKeyDown={(e) => onTreeKey(e, e.currentTarget)}
        data-over={over}
        {...drop('', setOver)}
        onClick={(e) => e.target === e.currentTarget && clearSelection()}
      >
        {root && <Children node={root} depth={0} filtering={!!q} />}
        {empty && <p class="tree-empty">{q ? 'Nothing matches.' : 'No notes yet.'}</p>}
      </div>

      {count > 0 && (
        <div class="selection-bar" role="status">
          <span>
            {count} {count === 1 ? 'note' : 'notes'} selected
          </span>
          <button class="quiet-btn" title={`Ask ${ASSISTANT} about these`} onClick={() => askAbout([...selected.value])}>
            <Icon name="assistant" size={14} />
            Ask
          </button>
          <button class="quiet-btn" title="Clear the selection (Esc)" onClick={clearSelection}>
            Clear
          </button>
        </div>
      )}

      <div class="sidebar-foot">
        {/* Only there when something is in it: an empty trash is nothing to visit. */}
        {trash.value.length > 0 && (
          <button class="quiet-btn" aria-pressed={view.value === 'trash'} onClick={() => go(view.value === 'trash' ? 'note' : 'trash')}>
            <Icon name="trash" size={16} />
            Trash
            <span class="foot-count">{trash.value.length}</span>
          </button>
        )}
        <button class="quiet-btn" aria-pressed={view.value === 'settings'} onClick={() => go(view.value === 'settings' ? 'note' : 'settings')}>
          <Icon name="gear" size={16} />
          Settings
        </button>
      </div>
      <PaneResizer pane="sidebar" label="Resize the file tree" />
    </aside>
  );
}

/** Keep notes that match, folders that match (with everything inside), and the folders leading to them. */
function prune(node: FolderNode, q: string): FolderNode | null {
  if (node.path && node.name.toLowerCase().includes(q)) return node;
  const folders = node.folders.map((f) => prune(f, q)).filter((f): f is FolderNode => !!f);
  const notes = node.notes.filter((n) => n.title.toLowerCase().includes(q) || n.snippet.toLowerCase().includes(q));
  if (node.path && !folders.length && !notes.length) return null;
  return { ...node, folders, notes };
}
