// Toasts and confirmations. Native dialogs are never used: they break
// the visual language and block the whole window.
import { signal } from '@preact/signals';
import type { IconName } from '../ui/Icon';

export type Toast = {
  id: number;
  text: string;
  action?: { label: string; run: () => void };
  tone?: 'state' | 'plain';
  /** What happened, shown before the text: filed, imported, ready… */
  icon?: IconName;
};

export const toasts = signal<Toast[]>([]);
let nextId = 1;

export function toast(text: string, opts: Omit<Toast, 'id' | 'text'> & { ms?: number } = {}): number {
  const t: Toast = { id: nextId++, text, action: opts.action, tone: opts.tone ?? 'plain' };
  toasts.value = [...toasts.value.slice(-2), t];
  window.setTimeout(() => dismiss(t.id), opts.ms ?? (t.action ? 6000 : 3200));
  return t.id;
}

export function dismiss(id: number) {
  toasts.value = toasts.value.filter((t) => t.id !== id);
}

export type ConfirmRequest = {
  title: string;
  body?: string;
  confirm: string;
  /** A switch, off at first, for doing more than what was asked; body then replaces the text above. */
  option?: { label: string; body: string };
  resolve: (ok: boolean, option: boolean) => void;
};

export const confirmation = signal<ConfirmRequest | null>(null);

export async function confirm(title: string, confirmLabel: string, body?: string): Promise<boolean> {
  return (await confirmWith(title, confirmLabel, body)).ok;
}

/** confirm, with a switch in it. */
export function confirmWith(title: string, confirmLabel: string, body?: string, option?: ConfirmRequest['option']): Promise<{ ok: boolean; option: boolean }> {
  return new Promise((resolve) => {
    confirmation.value = {
      title,
      body,
      confirm: confirmLabel,
      option,
      resolve: (ok, option) => {
        confirmation.value = null;
        resolve({ ok, option: ok && option });
      },
    };
  });
}
