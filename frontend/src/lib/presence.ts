import { useEffect, useState } from 'preact/hooks';

/**
 * Keep something mounted while it animates out. Returns whether to render
 * it, and whether it's on its way out (to switch to the closing animation).
 */
export function usePresence(open: boolean, exitMs: number): { mounted: boolean; leaving: boolean } {
  const [mounted, setMounted] = useState(open);
  useEffect(() => {
    if (open) {
      setMounted(true);
      return;
    }
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const t = window.setTimeout(() => setMounted(false), reduce ? 0 : exitMs);
    return () => clearTimeout(t);
  }, [open]);
  return { mounted: mounted || open, leaving: !open && mounted };
}
