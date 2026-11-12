// Drag and drop between tree rows, plus the one inline edit at a time
// (naming a new folder, or renaming one).
import { signal } from '@preact/signals';
import { moveNotes, selected } from '../../state/selection';
import { baseName, moveFolder, moveNote } from '../../state/tree';

const NOTE = 'text/x-thynote-note';
const FOLDER = 'text/x-thynote-folder';

export type Editing = { kind: 'new'; parent: string } | { kind: 'rename'; path: string } | null;
export const editing = signal<Editing>(null);

/** Dragging a selected note drags the whole selection. */
export function dragNote(id: string) {
  return {
    draggable: true,
    onDragStart: (e: DragEvent) => {
      const sel = selected.peek();
      start(e, NOTE, sel.has(id) && sel.size > 1 ? [...sel].join('\n') : id);
    },
  };
}

export function dragFolder(path: string) {
  return { draggable: true, onDragStart: (e: DragEvent) => start(e, FOLDER, path) };
}

function start(e: DragEvent, type: string, value: string) {
  e.stopPropagation();
  e.dataTransfer!.setData(type, value);
  e.dataTransfer!.effectAllowed = 'move';
}

/** Make an element a drop target for folder `target` ("" = top level). */
export function drop(target: string, setOver: (v: boolean) => void) {
  const accepts = (e: DragEvent) => {
    const types = e.dataTransfer?.types ?? [];
    return types.includes(NOTE) || types.includes(FOLDER);
  };
  return {
    onDragOver: (e: DragEvent) => {
      if (!accepts(e)) return;
      e.preventDefault();
      e.stopPropagation(); // the innermost folder wins
      setOver(true);
    },
    onDragLeave: (e: DragEvent) => {
      if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node)) setOver(false);
    },
    onDrop: (e: DragEvent) => {
      e.preventDefault();
      e.stopPropagation();
      setOver(false);
      const note = e.dataTransfer!.getData(NOTE);
      const folder = e.dataTransfer!.getData(FOLDER);
      const ids = note ? note.split('\n') : [];
      if (ids.length === 1) void moveNote(ids[0], target);
      if (ids.length > 1) void moveNotes(ids, target);
      if (folder) {
        const to = target ? `${target}/${baseName(folder)}` : baseName(folder);
        if (folder !== target) void moveFolder(folder, to);
      }
    },
  };
}
