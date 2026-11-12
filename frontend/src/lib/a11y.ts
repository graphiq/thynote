// Screen-reader and keyboard helpers: a live region for announcing things
// that happen out of view, focus trapping for dialogs and popovers, and
// arrow-key movement through a list of items.
import { useLayoutEffect } from 'preact/hooks';

let region: HTMLElement | null = null;

/**
 * Say something to screen readers without moving focus ("Assistant replied").
 * Visual feedback (toasts) already announces itself; this is for the rest.
 */
export function announce(text: string) {
  if (!region) {
    region = document.createElement('div');
    region.className = 'sr-only';
    region.setAttribute('role', 'status');
    region.setAttribute('aria-live', 'polite');
    document.body.appendChild(region);
  }
  // Clear first so repeating the same message is still read out.
  region.textContent = '';
  const el = region;
  setTimeout(() => (el.textContent = text), 50);
}

const FOCUSABLE = 'button:not([disabled]), [href], input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

export const focusables = (root: HTMLElement) =>
  [...root.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => el.tabIndex >= 0 && (el.offsetParent !== null || el === document.activeElement));

/**
 * While open: keep Tab inside the element, and on close put focus back where
 * it was before (the button or row that opened it).
 */
export function useFocusTrap(ref: { current: HTMLElement | null }, open: boolean, fallback?: () => HTMLElement | null) {
  // A layout effect, so "before" is read before anything inside takes focus.
  useLayoutEffect(() => {
    if (!open) return;
    const active = document.activeElement as HTMLElement | null;
    // Opened from something that has since gone (a menu item): use the fallback.
    const before = active && active !== document.body ? active : (fallback?.() ?? null);
    const onKey = (e: KeyboardEvent) => {
      const root = ref.current;
      if (e.key !== 'Tab' || !root) return;
      const items = focusables(root);
      if (!items.length) return;
      const first = items[0];
      const last = items[items.length - 1];
      const inside = root.contains(document.activeElement);
      if (e.shiftKey && (document.activeElement === first || !inside)) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && (document.activeElement === last || !inside)) {
        e.preventDefault();
        first.focus();
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => {
      window.removeEventListener('keydown', onKey, true);
      // Only restore if focus would otherwise be lost: it is nowhere, or inside
      // the closing element (cleanup runs before it leaves the page).
      const at = document.activeElement;
      const lost = !at || at === document.body || !document.contains(at) || !!ref.current?.contains(at);
      if (before && document.contains(before) && lost) before.focus({ preventScroll: true });
    };
  }, [open]);
}

/**
 * Arrow-key movement between items matching selector inside container.
 * Returns true when the key was handled.
 */
export function arrowNav(e: KeyboardEvent, container: HTMLElement, selector: string, keys: 'vertical' | 'horizontal' | 'grid' = 'vertical', columns = 1): boolean {
  const items = [...container.querySelectorAll<HTMLElement>(selector)].filter((el) => el.offsetParent !== null);
  if (!items.length) return false;
  const i = items.indexOf(document.activeElement as HTMLElement);
  const step: Record<string, number> = {};
  if (keys !== 'horizontal') Object.assign(step, { ArrowDown: keys === 'grid' ? columns : 1, ArrowUp: keys === 'grid' ? -columns : -1 });
  if (keys !== 'vertical') Object.assign(step, { ArrowRight: 1, ArrowLeft: -1 });
  let next: number;
  if (e.key in step) next = i < 0 ? 0 : Math.min(items.length - 1, Math.max(0, i + step[e.key]));
  else if (e.key === 'Home') next = 0;
  else if (e.key === 'End') next = items.length - 1;
  else return false;
  e.preventDefault();
  items[next].focus();
  return true;
}
