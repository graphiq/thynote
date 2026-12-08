// Global shortcuts. "mod" is Ctrl on Windows/Linux, ⌘ on macOS.
type Handler = (e: KeyboardEvent) => void;

export const isMac = navigator.platform.toLowerCase().includes('mac');
export const modLabel = isMac ? '⌘' : 'Ctrl';

const bindings = new Map<string, Handler>();

function combo(e: KeyboardEvent): string {
  const parts: string[] = [];
  if (isMac ? e.metaKey : e.ctrlKey) parts.push('mod');
  if (e.shiftKey) parts.push('shift');
  if (e.altKey) parts.push('alt');
  parts.push(e.key.toLowerCase());
  return parts.join('+');
}

// Escape closes the topmost layer (dialog, finder, view) first.
const escapeStack: Array<() => void> = [];

/** Register an Escape handler for an open layer; returns its remover. */
export function onEscape(fn: () => void): () => void {
  escapeStack.push(fn);
  return () => {
    const i = escapeStack.lastIndexOf(fn);
    if (i >= 0) escapeStack.splice(i, 1);
  };
}

window.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && escapeStack.length) {
    e.preventDefault();
    escapeStack[escapeStack.length - 1]();
    return;
  }
  const fn = bindings.get(combo(e));
  if (fn) {
    e.preventDefault();
    fn(e);
  }
});

/** Bind a shortcut like "mod+k" or "escape"; returns an unbind function. */
export function bind(keys: string, fn: Handler): () => void {
  bindings.set(keys, fn);
  return () => {
    if (bindings.get(keys) === fn) bindings.delete(keys);
  };
}
