import { signal } from '@preact/signals';

export type View = 'note' | 'tasks' | 'schedule' | 'settings' | 'insights' | 'models';

export const view = signal<View>('note');
export const finderOpen = signal(false);
export const agentOpen = signal(false);

export function go(v: View) {
  view.value = v;
  finderOpen.value = false;
}
