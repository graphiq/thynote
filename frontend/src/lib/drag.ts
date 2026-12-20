// What can be dragged around the app: notes and folders from the tree, and
// panes by their header. A pane also carries its note, so dropping it on a
// folder files the note there.

export type Dragged = { notes?: string[]; folder?: string; pane?: string };

const TYPE = 'text/x-thynote'; // marks a drag as ours; text, files and other apps' drags have no such thing
let last: Dragged = {}; // a drop target can't read a drag's data before the drop, so it's kept here

export function startDrag(e: DragEvent, what: Dragged) {
  e.stopPropagation();
  e.dataTransfer!.setData(TYPE, '1');
  e.dataTransfer!.effectAllowed = 'move';
  last = what;
}

/** What this drag carries; nothing if it isn't one of ours. */
export const dragged = (e: DragEvent): Dragged => (e.dataTransfer?.types.includes(TYPE) ? last : {});
