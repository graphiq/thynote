// The writing area: one note, or several side by side. Every pane is a direct
// child, put in its place with CSS, so splitting, moving or closing one never
// rebuilds another's editor: its undo history, cursor and scroll stay.
import { signal } from '@preact/signals';
import { useEffect, useLayoutEffect, useMemo, useRef } from 'preact/hooks';
import { ALL, arrange, half, styleOf, type Box, type Divider as Between, type Side } from '../../lib/layout';
import { dragged, startDrag, type Dragged } from '../../lib/drag';
import { openBeside, openInPane } from '../../state/notes';
import type { NotePane } from '../../state/notePane';
import { closeOthers, closePane } from '../../state/session';
import {
  area, canSplit, cramped, cyclePane, focused, focusPane, inOrder, isSplit, layout, MAX_PANES, movePane, paneOf, panes, resizeSplit, splitPane, takeFocus,
} from '../../state/split';
import { Icon } from '../../ui/Icon';
import { openMenu } from '../../ui/Menu';
import { NoteIcon } from '../../ui/NoteIcon';
import { NotePage } from './NotePage';
import { PaneContext } from './pane';
import './panes.css';

export function Panes() {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current!;
    // Hidden behind another screen it has no size; what it had still holds.
    const measure = () => el.clientWidth && (area.value = { width: el.clientWidth, height: el.clientHeight });
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  const { panes: boxes, dividers } = arrange(layout.value);
  return (
    <div class="panes" ref={ref} data-split={isSplit.value} {...dropTarget}>
      {panes.value.map((p) => (
        <Pane key={p.id} pane={p} box={cramped.value ? undefined : boxes.get(p.id)} />
      ))}
      {!cramped.value && dividers.map((d) => <Divider key={d.path} between={d} />)}
      <DropHint boxes={boxes} />
    </div>
  );
}

/** One pane. Without a box there's no room for all of them, and only the one you're in shows, in full. */
function Pane({ pane, box }: { pane: NotePane; box?: Box }) {
  const ref = useRef<HTMLElement>(null);
  const here = focused.value === pane;
  const id = pane.note.value?.id;

  // Going to this pane from outside (the finder, a mention in another note)
  // takes the cursor along, so you don't go on typing in the note you left.
  useEffect(() => {
    const at = here && document.activeElement?.closest('.note-pane');
    if (at && at !== ref.current) takeFocus(pane);
  }, [here, id]);

  const enter = () => focusPane(pane);
  // The same element each time: moving or resizing the pane doesn't render its page again.
  const page = useMemo(
    () => (
      <PaneContext.Provider value={pane}>
        <NotePage />
      </PaneContext.Provider>
    ),
    [pane],
  );
  return (
    <section
      id={pane.id}
      ref={ref}
      class="note-pane"
      tabIndex={-1}
      aria-label={isSplit.value ? nameOf(pane) : undefined}
      data-here={here}
      hidden={!box && !here}
      style={styleOf(box ?? ALL)}
      // Using a pane is what goes to it. Not merely getting focus: closing the
      // finder hands focus back to the pane you were in, not the one you chose.
      onPointerDownCapture={enter}
      onKeyDownCapture={enter}
      onKeyUpCapture={(e) => e.key === 'Tab' && enter()}
    >
      {isSplit.value && <PaneHead pane={pane} />}
      <div class="note-pane-body">{page}</div>
    </section>
  );
}

const nameOf = (p: NotePane) => (!p.note.value ? 'No note open' : p.sealed.value ? 'Locked note' : p.title.value || 'Untitled');

/** Only there with several panes: which note it is, a grip to move it, and a way to close it. */
function PaneHead({ pane }: { pane: NotePane }) {
  const note = pane.note.value;
  const all = panes.value.length;
  return (
    <header
      class="note-pane-head"
      title="Drag to move this pane. Middle-click closes it"
      draggable
      // Middle-click closes, as it does a browser tab. Its mousedown would
      // otherwise start Windows' autoscroll.
      onMouseDown={(e) => e.button === 1 && e.preventDefault()}
      onAuxClick={(e) => e.button === 1 && void closePane(pane)}
      onDragStart={(e) => startDrag(e, { pane: pane.id, notes: note ? [note.id] : undefined })}
      onContextMenu={(e) =>
        openMenu(e, [
          { label: 'Split right', icon: 'splitRight', run: () => void splitPane(pane, 'right') },
          { label: 'Split down', icon: 'splitDown', run: () => void splitPane(pane, 'bottom') },
          null,
          { label: 'Close the other panes', run: () => void closeOthers(pane) },
          { label: 'Close pane', icon: 'close', run: () => void closePane(pane) },
        ])
      }
    >
      {note && <NoteIcon name={note.icon || (note.locked ? 'lock' : '')} size={14} />}
      <span class="note-pane-title" dir="auto">
        {nameOf(pane)}
      </span>
      {pane.saveState.value === 'error' && <span class="status-error">Not saved yet</span>}
      {cramped.value && (
        <button class="note-pane-count" title="There's no room for all of them. Show the next one (F6)" onClick={() => cyclePane(1)}>
          {inOrder().indexOf(pane) + 1} of {all}
        </button>
      )}
      <button class="note-pane-close" title="Close pane" aria-label="Close pane" onClick={() => void closePane(pane)}>
        <Icon name="close" size={13} />
      </button>
    </header>
  );
}

// ---------- resizing ----------

const STEP = 0.03; // of the space, per arrow key

/** The line between two halves of a split: drag it to share the space, double-click for equal halves. */
function Divider({ between: d }: { between: Between }) {
  const row = d.dir === 'row';

  const onPointerDown = (e: PointerEvent) => {
    if (e.button !== 0) return;
    e.preventDefault(); // no text selection, and the editor keeps its cursor
    const handle = e.currentTarget as HTMLElement;
    const size = (el: HTMLElement) => el.getBoundingClientRect()[row ? 'width' : 'height'];
    const start = (el: HTMLElement) => el.getBoundingClientRect()[row ? 'left' : 'top'];
    const space = handle.parentElement!;
    const held = (row ? e.clientX : e.clientY) - start(handle); // the line stays where you took it
    const move = (ev: PointerEvent) => resizeSplit(d.path, ((row ? ev.clientX : ev.clientY) - held - start(space)) / size(space));
    handle.setPointerCapture(e.pointerId);
    handle.dataset.resizing = 'true';
    handle.addEventListener('pointermove', move);
    const end = () => {
      handle.removeEventListener('pointermove', move);
      delete handle.dataset.resizing;
    };
    handle.addEventListener('lostpointercapture', end, { once: true }); // released or cancelled
  };

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return; // Alt+arrows go back and forward
    if (e.key === (row ? 'ArrowRight' : 'ArrowDown')) resizeSplit(d.path, d.ratio + STEP);
    else if (e.key === (row ? 'ArrowLeft' : 'ArrowUp')) resizeSplit(d.path, d.ratio - STEP);
    else if (e.key === 'Enter') resizeSplit(d.path, 0.5);
    else return;
    e.preventDefault();
  };

  return (
    <div class="split-space" style={styleOf(d.box)}>
      <div
        class="split-divider"
        data-dir={d.dir}
        style={{ [row ? 'left' : 'top']: d.at }}
        role="separator"
        aria-orientation={row ? 'vertical' : 'horizontal'}
        aria-label="Resize the panes"
        aria-valuenow={Math.round(d.ratio * 100)}
        aria-valuemin={5}
        aria-valuemax={95}
        tabIndex={0}
        title="Drag to resize, double-click for equal halves"
        onPointerDown={onPointerDown}
        onDblClick={() => resizeSplit(d.path, 0.5)}
        onKeyDown={onKeyDown}
      />
    </div>
  );
}

// ---------- dropping ----------

type Spot = { pane: NotePane; side: Side | 'centre' };
const spot = signal<Spot | null>(null);
const EDGE = 0.25; // how much of a pane, from each edge, splits it; the middle takes the pane

/** Where a drag would land: an edge of the pane under the pointer, or its middle. */
function spotAt(e: DragEvent): Spot | null {
  const { pane: lifted, notes } = dragged(e);
  const el = (e.target as Element).closest<HTMLElement>('.note-pane');
  const pane = panes.peek().find((p) => p.id === el?.id);
  if (!el || !pane || !(lifted || notes)) return null;
  // A pane, or a note that's already open, moves; any other note needs a pane of its own at an edge.
  const moving = lifted ?? paneOf(notes![0])?.id;
  if (moving === pane.id) return null;
  const r = el.getBoundingClientRect();
  const [x, y] = [(e.clientX - r.left) / r.width, (e.clientY - r.top) / r.height];
  const edges: [Side, number][] = [['left', x], ['right', 1 - x], ['top', y], ['bottom', 1 - y]];
  const open = !cramped.peek() && !pane.isEmpty() && (moving || panes.peek().length < MAX_PANES);
  const near = open ? edges.filter(([side, far]) => far < EDGE && canSplit(pane, side)).sort((a, b) => a[1] - b[1])[0] : undefined;
  return { pane, side: near?.[0] ?? 'centre' };
}

async function drop({ pane, side }: Spot, { pane: lifted, notes = [] }: Dragged) {
  const moving = panes.peek().find((p) => p.id === lifted);
  if (moving) return movePane(moving, pane, side);
  const [first, ...rest] = notes;
  if (!(side === 'centre' ? await openInPane(first, pane) : await openBeside(first, side, pane))) return;
  // The rest of a selection goes beside it, as far as there's room.
  for (const id of rest) if (!(await openBeside(id))) return;
}

// Caught on the way down, before the editor, which would take the drag for text.
const dropTarget = {
  onDragOverCapture: (e: DragEvent) => {
    const at = spotAt(e);
    const was = spot.peek();
    if (at?.pane !== was?.pane || at?.side !== was?.side) spot.value = at;
    if (!at) return;
    e.preventDefault();
    e.stopPropagation();
    e.dataTransfer!.dropEffect = 'move';
  },
  onDragLeave: (e: DragEvent) => {
    if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node)) spot.value = null;
  },
  onDropCapture: (e: DragEvent) => {
    const at = spotAt(e);
    spot.value = null;
    if (!at) return;
    e.preventDefault();
    e.stopPropagation();
    void drop(at, dragged(e));
  },
};
window.addEventListener('dragend', () => (spot.value = null), true); // dropped outside, or Escape

/** The space the drag would take, lit up. */
function DropHint({ boxes }: { boxes: Map<string, Box> }) {
  const at = spot.value;
  if (!at) return null;
  const box = cramped.value ? ALL : boxes.get(at.pane.id);
  return box ? <div class="drop-hint" style={styleOf(at.side === 'centre' ? box : half(box, at.side))} /> : null;
}
