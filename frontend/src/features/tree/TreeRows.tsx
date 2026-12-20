import { useRef, useState } from 'preact/hooks';
import type { notes } from '../../lib/api';
import { focusOnMount } from '../../lib/focus';
import { cleanSnippet } from '../../lib/format';
import { current, followNote, newNote, openBeside, openNote, title } from '../../state/notes';
import {
  createFolder, deleteFolder, deleteNote, expanded, moveFolder, moveNote, parentOf, setExpanded, type FolderNode,
  folderOverrides,
} from '../../state/tree';
import { askAbout, clearSelection, clickNote, deleteNotes, moveNotes, selected } from '../../state/selection';
import { openIds } from '../../state/split';
import { view } from '../../state/ui';
import { lockNote, removeLock } from '../../state/vault';
import { Icon } from '../../ui/Icon';
import { menuPoint, openMenu, type MenuItem } from '../../ui/Menu';
import { NoteIcon } from '../../ui/NoteIcon';
import { openColorPicker, openIconPicker } from '../../ui/Pickers';
import { colorVar, folderColor } from '../../lib/folderColors';
import { dragFolder, dragNote, drop, editing } from './dnd';
import { rowFocus } from './keys';
import { ASSISTANT } from '../../lib/assistant';

type Props = { node: FolderNode; depth: number; filtering: boolean };

/** A folder's contents: subfolders first, then notes, like a file explorer. */
export function Children({ node, depth, filtering }: Props) {
  const e = editing.value;
  return (
    <>
      {e?.kind === 'new' && e.parent === node.path && (
        <NameInput depth={depth} initial="" onDone={(name) => name && void createFolder(join(node.path, name))} />
      )}
      {node.folders.map((f) => (
        <FolderRow key={f.path} node={f} depth={depth} filtering={filtering} />
      ))}
      {node.notes.map((n) => (
        <NoteRow key={n.id} note={n} depth={depth} />
      ))}
    </>
  );
}

function FolderRow({ node, depth, filtering }: Props) {
  const [over, setOver] = useState(false);
  const open = filtering || expanded.value.has(node.path);
  const e = editing.value;
  const total = count(node);

  const items: MenuItem[] = [
    { label: 'New note', icon: 'write', run: () => void newNote(node.path) },
    { label: 'New folder inside', icon: 'folderPlus', run: () => (setExpanded(node.path, true), (editing.value = { kind: 'new', parent: node.path })) },
    null,
    { label: 'Rename', icon: 'pencil', run: () => (editing.value = { kind: 'rename', path: node.path }) },
    { label: 'Colour…', icon: 'palette', run: () => openColorPicker(node.path, folderOverrides.peek().get(node.path) ?? '', menuPoint.x, menuPoint.y) },
    ...(parentOf(node.path) ? [{ label: 'Move to top level', icon: 'arrowUp' as const, run: () => void moveFolder(node.path, node.name) }] : []),
    { label: 'Delete folder', icon: 'trash', danger: true, run: () => void deleteFolder(node.path) },
  ];

  return (
    <div role="none" class="tree-group" data-over={over} {...drop(node.path, setOver)}>
      {e?.kind === 'rename' && e.path === node.path ? (
        <NameInput depth={depth} initial={node.name} onDone={(name) => name && void moveFolder(node.path, join(parentOf(node.path), name))} />
      ) : (
        <div
          class="tree-row"
          role="treeitem"
          aria-expanded={open}
          aria-level={depth + 1}
          aria-label={`${node.name}, folder, ${total} ${total === 1 ? 'note' : 'notes'}`}
          data-path={node.path}
          style={{ '--depth': depth }}
          {...rowFocus(`f:${node.path}`)}
          {...dragFolder(node.path)}
          onClick={() => setExpanded(node.path, !open)}
          onKeyDown={(ev) => ev.target === ev.currentTarget && ev.key === 'Enter' && setExpanded(node.path, !open)}
          onContextMenu={(ev) => openMenu(ev, items)}
        >
          <span class="tree-caret" data-open={open} aria-hidden="true">
            <Icon name="caret" size={11} />
          </span>
          <span class="tree-folder-icon" aria-hidden="true" style={{ color: colorVar(folderColor(node.path, folderOverrides.value.get(node.path))) }}>
            <Icon name={open ? 'folderOpen' : 'folder'} size={16} />
          </span>
          <span class="tree-label">{node.name}</span>
          {total > 0 && <span class="tree-count">{total}</span>}
          <span class="tree-actions">
            <button class="tree-act" tabIndex={-1} title="New note here" aria-label={`New note in ${node.name}`} onClick={(ev) => (ev.stopPropagation(), void newNote(node.path))}>
              <Icon name="plus" size={14} />
            </button>
            <button class="tree-act" tabIndex={-1} title="More" aria-label={`More for ${node.name}`} onClick={(ev) => openMenu(ev, items)}>
              <Icon name="more" size={14} />
            </button>
          </span>
        </div>
      )}
      {open && (
        <div role="group" class="tree-children">
          <Children node={node} depth={depth + 1} filtering={filtering} />
        </div>
      )}
    </div>
  );
}

function NoteRow({ note: n, depth }: { note: notes.Summary; depth: number }) {
  const isCurrent = current.value?.id === n.id;
  const sel = selected.value;
  const isSelected = sel.has(n.id);
  const label = (isCurrent ? title.value : n.title) || 'Untitled'; // live while typing the title

  // Right-clicking inside a multi-selection acts on all of it.
  const many = isSelected && sel.size > 1 ? [...sel] : null;
  const items: MenuItem[] = many
    ? [
        { label: `Ask ${ASSISTANT} about these ${many.length}`, icon: 'assistant', run: () => askAbout(many) },
        { label: `Move ${many.length} notes to top level`, icon: 'arrowUp', run: () => void moveNotes(many, '') },
        null,
        { label: `Delete ${many.length} notes`, icon: 'trash', danger: true, run: () => void deleteNotes(many) },
      ]
    : [
        { label: 'Open', icon: 'note', run: () => void openNote(n.id) },
        { label: 'Open beside', icon: 'splitRight', run: () => void openBeside(n.id) },
        ...(n.locked ? [] : [{ label: `Ask ${ASSISTANT} about it`, icon: 'assistant' as const, run: () => askAbout([n.id]) }]),
        { label: n.icon ? 'Change icon…' : 'Choose an icon…', icon: 'smiley', run: () => openIconPicker(n.id, n.icon, menuPoint.x, menuPoint.y) },
        ...(n.folder ? [{ label: 'Move to top level', icon: 'arrowUp' as const, run: () => void moveNote(n.id, '') }] : []),
        n.locked ? { label: 'Remove lock', icon: 'lock', run: () => void removeLock(n.id) } : { label: 'Lock note', icon: 'lock', run: () => void lockNote(n.id) },
        null,
        { label: 'Delete note', icon: 'trash', danger: true, run: () => void deleteNote(n) },
      ];
  return (
    <div
      role="treeitem"
      class="tree-row tree-note"
      aria-level={depth + 1}
      aria-current={isCurrent && view.value === 'note' ? 'page' : undefined}
      style={{ '--depth': depth }}
      {...rowFocus(`n:${n.id}`)}
      data-id={n.id}
      aria-selected={isSelected}
      data-current={isCurrent && view.value === 'note'}
      data-open={openIds.value.has(n.id) && view.value === 'note'}
      data-untitled={label === 'Untitled'}
      title={cleanSnippet(n.snippet) || undefined}
      {...dragNote(n.id)}
      onClick={(ev) => {
        if (!clickNote(ev, n.id)) void openNote(n.id);
      }}
      onKeyDown={(ev) => {
        if (ev.key === 'Enter') followNote(ev, n.id);
        else if (ev.key === ' ') {
          // Space selects (with Ctrl/Shift, adds or extends), like a click.
          ev.preventDefault();
          clickNote({ ctrlKey: true, metaKey: ev.metaKey, shiftKey: ev.shiftKey } as MouseEvent, n.id);
        }
      }}
      onContextMenu={(ev) => {
        if (!isSelected) clearSelection(); // right-clicking elsewhere starts fresh
        openMenu(ev, items);
      }}
    >
      <span class="tree-caret" aria-hidden="true" />
      <NoteIcon name={n.icon || (n.locked ? 'lock' : '')} size={15} />
      <span class="tree-label">{label}</span>
    </div>
  );
}

function NameInput({ depth, initial, onDone }: { depth: number; initial: string; onDone: (name: string) => void }) {
  const [v, setV] = useState(initial);
  const finished = useRef(false);
  const finish = (name: string) => {
    if (finished.current) return;
    finished.current = true;
    editing.value = null;
    onDone(name);
  };
  return (
    <div class="tree-row tree-editing" style={{ '--depth': depth }}>
      <span class="tree-caret" />
      <Icon name="folder" size={16} />
      <input
        class="tree-input"
        aria-label="Folder name"
        ref={focusOnMount}
        value={v}
        placeholder="Folder name"
        onInput={(e) => setV(e.currentTarget.value)}
        onBlur={() => finish(v.trim())}
        onKeyDown={(e) => {
          if (e.key === 'Enter') finish(v.trim());
          if (e.key === 'Escape') {
            e.stopPropagation(); // cancel the edit, not the screen
            finish('');
          }
        }}
      />
    </div>
  );
}

const join = (parent: string, name: string) => (parent ? `${parent}/${name}` : name);
const count = (n: FolderNode): number => n.notes.length + n.folders.reduce((s, f) => s + count(f), 0);
