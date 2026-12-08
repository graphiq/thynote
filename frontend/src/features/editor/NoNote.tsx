// Shown when no note is open: after deleting the only note in your history,
// or before you've written anything at all.
import { useEffect, useState } from 'preact/hooks';
import { Notes, on, type notes } from '../../lib/api';
import { modLabel } from '../../lib/keys';
import { pretty } from '../../lib/format';
import { ago } from '../../lib/time';
import { newNote, openNote } from '../../state/notes';
import { finderOpen } from '../../state/ui';
import { Icon } from '../../ui/Icon';
import { NoteIcon } from '../../ui/NoteIcon';
import { Logo } from '../../ui/Logo';

export function NoNote() {
  const [recent, setRecent] = useState<notes.Summary[] | null>(null);
  useEffect(() => {
    const load = () => Notes.Recent(5).then((r) => setRecent(r ?? [])).catch(() => setRecent([]));
    void load();
    return on('notes:changed', () => void load());
  }, []);

  return (
    <div class="no-note">
      <div class="no-note-inner stagger">
        <span class="no-note-mark" aria-hidden="true">
          <Logo size={34} />
        </span>
        <h1 class="no-note-title">No note open</h1>
        <p class="muted no-note-text">
          {recent && recent.length === 0 ? 'Nothing here yet. Your first note is one keystroke away.' : 'Pick one below or from the tree, or start a new one.'}
        </p>
        <div class="no-note-actions">
          <button class="quiet-btn" data-accent onClick={() => void newNote()}>
            <Icon name="write" size={15} />
            New note
            <span class="kbd">{modLabel} N</span>
          </button>
          <button class="quiet-btn" onClick={() => (finderOpen.value = true)}>
            <Icon name="search" size={15} />
            Find a note
            <span class="kbd">{modLabel} K</span>
          </button>
        </div>
        {recent && recent.length > 0 && (
          <div class="no-note-recent">
            <p class="label">Recent</p>
            <ul>
              {recent.map((n) => (
                <li key={n.id}>
                  <button class="no-note-row" onClick={() => void openNote(n.id)}>
                    <NoteIcon name={n.icon} />
                    <span class="no-note-row-title" dir="auto">
                      {n.title || 'Untitled'}
                    </span>
                    {n.folder && <span class="no-note-row-folder">{pretty(n.folder)}</span>}
                    <span class="no-note-row-when">{ago(n.updatedAt)}</span>
                  </button>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </div>
  );
}
