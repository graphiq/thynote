// How wide the side panes are. Each width is a CSS variable the pane's own
// styles use; tokens.css holds the defaults. Only a width the user chose is
// saved, per device like the rest of the layout.
import { effect, signal } from '@preact/signals';

export type Pane = 'sidebar' | 'agent';

type Spec = { css: string; normal: number; min: number; share: number };

/** share: the most of the window a pane may take, so the note keeps at least 30%. */
export const PANES: Record<Pane, Spec> = {
  sidebar: { css: '--sidebar', normal: 248, min: 200, share: 0.3 },
  agent: { css: '--pane', normal: 340, min: 280, share: 0.4 },
};

const KEY = 'thynote.panes';

const chosen = signal<Partial<Record<Pane, number>>>(load());
const room = signal(Infinity); // the window's width, in the page's own (unzoomed) pixels

/** The widest a pane can be right now. Never below its normal width. */
export const widest = (p: Pane) => Math.max(PANES[p].normal, Math.round(room.value * PANES[p].share));

/** A pane's width as shown: the chosen one, as far as the window allows. */
export const widthOf = (p: Pane) => Math.min(chosen.value[p] ?? PANES[p].normal, widest(p));

export function setWidth(p: Pane, px: number) {
  const width = Math.round(Math.max(PANES[p].min, Math.min(widest(p), px)));
  chosen.value = { ...chosen.peek(), [p]: width };
}

export function resetWidth(p: Pane) {
  const { [p]: _, ...rest } = chosen.peek();
  chosen.value = rest;
  saveWidths();
}

/** Called when a drag ends rather than on every move. */
export function saveWidths() {
  try {
    localStorage.setItem(KEY, JSON.stringify(chosen.peek()));
  } catch {
    /* storage unavailable: the widths just won't come back */
  }
}

function load(): Partial<Record<Pane, number>> {
  const out: Partial<Record<Pane, number>> = {};
  try {
    const saved = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Record<string, unknown> | null;
    for (const p of Object.keys(PANES) as Pane[]) {
      const w = saved?.[p];
      if (typeof w === 'number' && w >= PANES[p].min) out[p] = w;
    }
  } catch {
    /* storage unavailable or damaged: the normal widths */
  }
  return out;
}

effect(() => {
  for (const p of Object.keys(PANES) as Pane[]) {
    document.documentElement.style.setProperty(PANES[p].css, `${widthOf(p)}px`);
  }
});

/** Follow the window's size (and zoom): a narrower one narrows wide panes, and they come back. */
export function followRoom(shell: HTMLElement): () => void {
  const measure = () => (room.value = shell.clientWidth);
  measure();
  const observer = new ResizeObserver(measure);
  observer.observe(shell);
  return () => observer.disconnect();
}
