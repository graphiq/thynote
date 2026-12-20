// "Mentioned in": the notes that @mention the open one, as a quiet line
// under the note. Nothing shows when no note mentions it.
import { useEffect, useState } from 'preact/hooks';
import { Notes, on, type notes } from '../../lib/api';
import { followNote } from '../../state/notes';
import { usePane } from './pane';

export function Backlinks() {
  const id = usePane().note.value?.id;
  const [links, setLinks] = useState<notes.Link[]>([]);
  useEffect(() => {
    if (!id) return setLinks([]);
    let live = true, timer = 0;
    const load = () => Notes.Backlinks(id).then((l) => live && setLinks(l ?? [])).catch(() => {});
    void load();
    // Another note gaining or losing a mention changes this list; edits come
    // in bursts while typing, so wait for a pause.
    const off = on<string>('notes:changed', (changed) => {
      if (changed === id) return; // this note's own edits can't add links to it
      window.clearTimeout(timer);
      timer = window.setTimeout(load, 800);
    });
    return () => {
      live = false;
      window.clearTimeout(timer);
      off();
    };
  }, [id]);

  if (links.length === 0) return null;
  return (
    <nav class="backlinks" aria-label="Notes that mention this one">
      <span class="backlinks-label">Mentioned in</span>
      {links.map((l) => (
        <button key={l.id} class="backlink" dir="auto" onClick={(e) => followNote(e, l.id)}>
          {l.title || 'Untitled'}
        </button>
      ))}
    </nav>
  );
}
