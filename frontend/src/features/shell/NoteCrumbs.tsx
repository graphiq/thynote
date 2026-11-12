import { useEffect, useState } from 'preact/hooks';
import { Notes, type notes } from '../../lib/api';
import { focusOnMount } from '../../lib/focus';
import { pretty } from '../../lib/format';
import { current, declineSuggestion, filedBy, moveCurrent, saveState, suggestion } from '../../state/notes';
import { Icon } from '../../ui/Icon';
import { colorVar, folderColor } from '../../lib/folderColors';
import { folderOverrides } from '../../state/tree';

/**
 * The open note's place and state, in the top bar so the page holds only
 * what you wrote: its folder (click to move it), a filing offer from the
 * schedule, and save status when it isn't simply saved.
 */
export function NoteCrumbs() {
  const note = current.value;
  if (!note) return null;
  const offer = suggestion.value;
  return (
    <div class="crumbs">
      <FolderPicker folder={note.folder} filed={!!filedBy.value} />
      {offer && (
        <span class="crumb-offer">
          <button
            class="crumb-offer-main"
            title={offer.why === 'content' ? 'Based on what this note is about' : `Because you're in ${offer.context} right now`}
            onClick={() => moveCurrent(offer.folder)}
          >
            <Icon name={offer.why === 'content' ? 'spark' : 'folder'} size={14} />
            File in {pretty(offer.folder)}?
          </button>
          <button class="crumb-offer-x" title="Keep it unfiled" aria-label="Keep it unfiled" onClick={() => declineSuggestion(note.id)}>
            <Icon name="close" size={12} />
          </button>
        </span>
      )}
      <SaveState />
    </div>
  );
}

const saveLabel: Record<string, string> = { saving: 'Saving…', error: 'Not saved yet, retrying' };

function SaveState() {
  const s = saveState.value;
  const label = saveLabel[s];
  return label ? (
    <span class="crumb-save" data-state={s}>
      {label}
    </span>
  ) : null;
}

function FolderPicker({ folder, filed }: { folder: string; filed: boolean }) {
  const [open, setOpen] = useState(false);
  const [folders, setFolders] = useState<notes.Folder[]>([]);
  const [query, setQuery] = useState('');

  useEffect(() => {
    if (!open) return;
    setQuery('');
    Notes.Folders().then((f) => setFolders(f ?? []));
    const close = (e: MouseEvent) => !(e.target as HTMLElement).closest('.folder-picker') && setOpen(false);
    window.addEventListener('mousedown', close);
    return () => window.removeEventListener('mousedown', close);
  }, [open]);

  const pick = (name: string) => {
    setOpen(false);
    void moveCurrent(name);
  };
  const q = query.trim().toLowerCase();
  const shown = folders.filter((f) => f.name.toLowerCase().includes(q));
  const exact = folders.some((f) => f.name.toLowerCase() === q);

  return (
    <div class="folder-picker">
      <button class="crumb crumb-folder" data-filed={filed} title="Move to another folder" onClick={() => setOpen(!open)}>
        <span class="crumb-folder-icon" style={folder ? { color: colorVar(folderColor(folder, folderOverrides.value.get(folder))) } : undefined}>
          <Icon name="folder" size={15} />
        </span>
        <span class="crumb-text">{folder ? pretty(folder) : 'Unfiled'}</span>
      </button>
      {open && (
        <div class="popover">
          <input
            class="field"
            ref={focusOnMount}
            placeholder="Move to… (use / for subfolders)"
            aria-label="Move to folder"
            value={query}
            onInput={(e) => setQuery(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && q) pick(shown[0]?.name.toLowerCase() === q ? shown[0].name : query.trim());
              if (e.key === 'Escape') {
                e.stopPropagation();
                setOpen(false);
              }
            }}
          />
          <div class="popover-list">
            {shown.map((f) => (
              <button key={f.name} class="popover-item" data-current={f.name === folder} onClick={() => pick(f.name)}>
                <span class="popover-path">{pretty(f.name)}</span>
                <span class="muted">{f.count}</span>
              </button>
            ))}
            {q && !exact && (
              <button class="popover-item" onClick={() => pick(query.trim())}>
                Create “{query.trim()}”
              </button>
            )}
            {folder && (
              <button class="popover-item muted" onClick={() => pick('')}>
                Remove from folder
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
