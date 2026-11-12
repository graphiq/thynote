// A small context menu, opened at the pointer (right-click) or under a button.
import { signal } from '@preact/signals';
import { useEffect, useRef } from 'preact/hooks';
import { onEscape } from '../lib/keys';
import { Icon, type IconName } from './Icon';

export type MenuItem = { label: string; icon?: IconName; run: () => void; danger?: boolean } | null; // null = divider

const menu = signal<{ x: number; y: number; items: MenuItem[] } | null>(null);

/** Where the last menu opened, so a follow-up picker can open in the same place. */
export const menuPoint = { x: 0, y: 0 };

/** Open at the event's pointer, or below the element for clicks on a button. */
export function openMenu(e: MouseEvent, items: MenuItem[]) {
  e.preventDefault();
  e.stopPropagation();
  if (e.type === 'contextmenu') {
    menu.value = { x: e.clientX, y: e.clientY, items };
  } else {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    menu.value = { x: r.left, y: r.bottom + 4, items };
  }
  menuPoint.x = menu.value.x;
  menuPoint.y = menu.value.y;
}

export function MenuLayer() {
  const m = menu.value;
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!m) return;
    // Keep it on screen.
    const el = ref.current!;
    const r = el.getBoundingClientRect();
    el.style.left = `${Math.min(m.x, window.innerWidth - r.width - 8)}px`;
    el.style.top = `${Math.min(m.y, window.innerHeight - r.height - 8)}px`;
    const close = (e: Event) => !el.contains(e.target as Node) && (menu.value = null);
    window.addEventListener('mousedown', close, true);
    window.addEventListener('blur', close);
    const off = onEscape(() => (menu.value = null));
    return () => {
      window.removeEventListener('mousedown', close, true);
      window.removeEventListener('blur', close);
      off();
    };
  }, [m]);

  if (!m) return null;
  return (
    <div class="menu" ref={ref} role="menu" style={{ left: m.x, top: m.y }}>
      {m.items.map((it, i) =>
        it ? (
          <button
            key={it.label}
            class="menu-item"
            role="menuitem"
            data-danger={it.danger}
            onClick={() => {
              menu.value = null;
              it.run();
            }}
          >
            {it.icon && <Icon name={it.icon} size={15} />}
            {it.label}
          </button>
        ) : (
          <hr key={i} class="menu-divider" />
        ),
      )}
    </div>
  );
}
