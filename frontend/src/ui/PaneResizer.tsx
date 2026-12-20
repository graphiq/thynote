// The edge between a side pane and the note: drag it to resize the pane,
// double-click for the normal width. With the keyboard: Tab to it, then
// arrows (Home and End for narrowest and widest, Enter for normal).
import { zoomLevel } from '../lib/zoom';
import { PANES, resetWidth, saveWidths, setWidth, widest, widthOf, type Pane } from '../state/panes';
import './paneresizer.css';

const STEP = 16; // px per arrow key

export function PaneResizer({ pane, label }: { pane: Pane; label: string }) {
  const grows = pane === 'sidebar' ? 1 : -1; // which way makes it wider

  const onPointerDown = (e: PointerEvent) => {
    if (e.button !== 0) return;
    e.preventDefault(); // no text selection, and the editor keeps its cursor
    const handle = e.currentTarget as HTMLElement;
    const box = handle.parentElement!;
    const x0 = e.clientX;
    const start = widthOf(pane);
    let moved = false;
    handle.setPointerCapture(e.pointerId);
    box.dataset.resizing = 'true'; // the open/close animation would lag behind the pointer
    const move = (ev: PointerEvent) => {
      if (ev.clientX === x0 && !moved) return;
      moved = true;
      setWidth(pane, start + (grows * (ev.clientX - x0)) / zoomLevel());
    };
    const end = () => {
      handle.removeEventListener('pointermove', move);
      delete box.dataset.resizing;
      if (moved) saveWidths();
    };
    handle.addEventListener('pointermove', move);
    handle.addEventListener('lostpointercapture', end, { once: true }); // released or cancelled
  };

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return; // Alt+arrows go back and forward
    if (e.key === 'ArrowRight') setWidth(pane, widthOf(pane) + grows * STEP);
    else if (e.key === 'ArrowLeft') setWidth(pane, widthOf(pane) - grows * STEP);
    else if (e.key === 'Home') setWidth(pane, PANES[pane].min);
    else if (e.key === 'End') setWidth(pane, widest(pane));
    else if (e.key === 'Enter') resetWidth(pane);
    else return;
    e.preventDefault();
    saveWidths();
  };

  return (
    <div
      class="pane-resizer"
      data-pane={pane}
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      aria-valuenow={widthOf(pane)}
      aria-valuemin={PANES[pane].min}
      aria-valuemax={widest(pane)}
      tabIndex={0}
      title="Drag to resize, double-click to reset"
      onPointerDown={onPointerDown}
      onDblClick={() => resetWidth(pane)}
      onKeyDown={onKeyDown}
    />
  );
}
