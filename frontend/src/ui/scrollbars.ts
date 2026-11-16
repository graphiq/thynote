// The app's own scrollbar: a thin rounded thumb in the theme's colours,
// drawn over the long scrolling areas (the note, the pages, the assistant,
// the sidebar) instead of the webview's native bar. Settings › Appearance
// chooses when it shows: never, while scrolling (and when the pointer is
// near the edge), or always. It's a pointer convenience only: keyboard and
// screen-reader scrolling are unchanged, so it's hidden from assistive tech.
import { zoomLevel } from '../lib/zoom';
import './scrollbars.css';

export type ScrollbarMode = 'hidden' | 'scrolling' | 'always';

/** The areas long enough to be worth a scrollbar. Small lists keep none. */
const AREAS = '.note-page, .view, .pane-scroll, .tree';

const INSET = 4; // px kept free at the top and bottom of the track
const MIN_THUMB = 28; // px; a thumb never gets smaller than this
const EDGE = 28; // px from the right edge where the pointer reveals it
const LINGER = 900; // ms it stays after scrolling stops

let mode: ScrollbarMode = 'scrolling';
const bars = new Map<HTMLElement, Bar>();

/** Show the app's scrollbars in this mode, from now on. */
export function setScrollbarMode(m: ScrollbarMode) {
  mode = m;
  document.documentElement.dataset.scrollbars = m;
  bars.forEach((b) => b.refresh());
}

/** Attach to the scrolling areas now and as they come and go. Call once. */
export function installScrollbars() {
  const scan = () => {
    document.querySelectorAll<HTMLElement>(AREAS).forEach((el) => {
      if (!bars.has(el)) bars.set(el, new Bar(el));
    });
    bars.forEach((b, el) => {
      if (!el.isConnected) {
        b.destroy();
        bars.delete(el);
      }
    });
  };
  let queued = false;
  // Any change to the page (a menu opening, a view switching) can cover or
  // uncover an area, so every thumb rechecks.
  new MutationObserver(() => {
    if (queued) return;
    queued = true;
    requestAnimationFrame(() => {
      queued = false;
      scan();
      bars.forEach((b) => b.refresh());
    });
  }).observe(document.body, { childList: true, subtree: true });
  window.addEventListener('resize', () => bars.forEach((b) => b.refresh()));
  scan();
}

class Bar {
  private thumb = document.createElement('div');
  private timer = 0;
  private near = false;
  private dragging = false;
  private frame = 0;
  private resize: ResizeObserver;

  constructor(private el: HTMLElement) {
    this.thumb.className = 'scroll-thumb';
    this.thumb.setAttribute('aria-hidden', 'true');
    document.body.appendChild(this.thumb);
    el.addEventListener('scroll', this.onScroll, { passive: true });
    el.addEventListener('pointermove', this.onPointer, { passive: true });
    el.addEventListener('pointerleave', this.onLeave, { passive: true });
    this.thumb.addEventListener('pointerdown', this.onDrag);
    this.thumb.addEventListener('pointerenter', () => this.show(true));
    this.thumb.addEventListener('pointerleave', () => this.show(false));
    // Content growing or the area resizing changes the thumb.
    this.resize = new ResizeObserver(() => this.refresh());
    this.resize.observe(el);
    if (el.firstElementChild) this.resize.observe(el.firstElementChild);
    this.refresh();
  }

  destroy() {
    this.el.removeEventListener('scroll', this.onScroll);
    this.el.removeEventListener('pointermove', this.onPointer);
    this.el.removeEventListener('pointerleave', this.onLeave);
    this.resize.disconnect();
    cancelAnimationFrame(this.frame);
    clearTimeout(this.timer);
    this.thumb.remove();
  }

  /** Recompute where the thumb goes, on the next frame. */
  refresh = () => {
    cancelAnimationFrame(this.frame);
    this.frame = requestAnimationFrame(() => this.place());
  };

  private place() {
    const { el, thumb } = this;
    const scrollable = el.scrollHeight - el.clientHeight;
    const r = el.getBoundingClientRect();
    if (mode === 'hidden' || scrollable < 2 || r.height < 60 || !el.isConnected || r.width === 0) {
      thumb.dataset.state = 'off';
      return;
    }
    const track = r.height - INSET * 2;
    const size = Math.max(MIN_THUMB, (track * el.clientHeight) / el.scrollHeight);
    const top = r.top + INSET + ((track - size) * el.scrollTop) / scrollable;
    // The rect is in screen pixels, but the page's CSS zoom scales a fixed
    // element's position and size: divide, or at 110% the thumb lands past
    // the edge (lib/zoom.ts).
    const z = zoomLevel();
    thumb.style.transform = `translate(${((r.right - 10) / z).toFixed(1)}px, ${(top / z).toFixed(1)}px)`;
    thumb.style.height = `${(size / z).toFixed(1)}px`;
    if (!this.dragging && [top + 2, top + size / 2, top + size - 2].some((y) => this.covered(r.right - 7, y))) {
      thumb.dataset.state = 'off'; // a menu, popover or overlay is over this spot
      return;
    }
    const visible = mode === 'always' || this.dragging || this.near || this.timer !== 0;
    thumb.dataset.state = visible ? 'on' : 'idle';
  }

  /**
   * Whether something other than the area itself is on top at this point
   * (a context menu, a popover, the finder, the sidebar overlaid on a narrow
   * window): the thumb belongs to the area, not above what covers it.
   */
  private covered(x: number, y: number): boolean {
    // Same coordinate space as getBoundingClientRect and pointer events.
    for (const hit of document.elementsFromPoint(x, y)) {
      if (hit === this.thumb || hit.classList.contains('scroll-thumb')) continue;
      return !(hit === this.el || this.el.contains(hit));
    }
    return false;
  }

  /** Keep it visible (hover, drag), or let it fade after a moment. */
  private show(hold: boolean) {
    this.near = hold;
    if (!hold) this.linger();
    this.refresh();
  }

  private linger() {
    clearTimeout(this.timer);
    this.timer = window.setTimeout(() => {
      this.timer = 0;
      this.refresh();
    }, LINGER);
  }

  private onScroll = () => {
    this.linger();
    this.refresh();
  };

  private onPointer = (e: PointerEvent) => {
    const near = this.el.getBoundingClientRect().right - e.clientX < EDGE;
    if (near !== this.near) this.show(near);
  };

  private onLeave = () => {
    if (this.near && !this.dragging) this.show(false);
  };

  // Dragging the thumb moves the content by the same share of its length.
  private onDrag = (e: PointerEvent) => {
    e.preventDefault();
    const { el, thumb } = this;
    thumb.setPointerCapture(e.pointerId);
    this.dragging = true;
    thumb.dataset.drag = 'true';
    const startY = e.clientY;
    const startTop = el.scrollTop;
    const track = el.getBoundingClientRect().height - INSET * 2;
    const size = thumb.getBoundingClientRect().height;
    const ratio = (el.scrollHeight - el.clientHeight) / Math.max(1, track - size);
    const move = (m: PointerEvent) => {
      el.scrollTop = startTop + (m.clientY - startY) * ratio;
    };
    const up = () => {
      this.dragging = false;
      delete thumb.dataset.drag;
      thumb.removeEventListener('pointermove', move);
      thumb.removeEventListener('pointerup', up);
      thumb.removeEventListener('pointercancel', up);
      this.linger();
      this.refresh();
    };
    thumb.addEventListener('pointermove', move);
    thumb.addEventListener('pointerup', up);
    thumb.addEventListener('pointercancel', up);
  };
}
