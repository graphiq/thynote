import { signal } from '@preact/signals';

export type View = 'note' | 'tasks' | 'schedule' | 'settings' | 'insights' | 'models' | 'trash';

export const view = signal<View>('note');

export type SettingsTab = 'assistant' | 'local' | 'smart' | 'appearance' | 'sync' | 'locked' | 'data' | 'general';
/** Kept here so the tab survives leaving Settings, and links can pick one. */
export const settingsTab = signal<SettingsTab>('assistant');
export const finderOpen = signal(false);
export const agentOpen = signal(false);

export function go(v: View) {
  view.value = v;
  finderOpen.value = false;
}
