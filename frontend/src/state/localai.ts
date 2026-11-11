// Model downloads outlive the screen that started them, so their progress
// lives here, fed by backend events.
import { signal } from '@preact/signals';
import { on } from '../lib/api';
import { toast } from './feedback';

export type Progress = {
  model: string;
  status: string;
  completed: number;
  total: number;
  done?: boolean;
  error?: string;
};

export const downloads = signal<Record<string, Progress>>({});
/** Bumps whenever the installed set may have changed. */
export const installedVersion = signal(0);

on<Progress>('localai:pull', (p) => {
  const next = { ...downloads.peek() };
  if (!p.done) {
    // Keep the last known size when Ollama sends a status without totals.
    const prev = next[p.model];
    next[p.model] = p.total ? p : { ...p, completed: prev?.completed ?? 0, total: prev?.total ?? 0 };
    downloads.value = next;
    return;
  }
  delete next[p.model];
  downloads.value = next;
  installedVersion.value++;
  if (p.error) toast(`Couldn't download ${p.model}: ${p.error}`);
  else if (p.status === 'done') toast(`${p.model} is ready`, { tone: 'state', icon: 'check' });
});

export function startDownload(model: string) {
  downloads.value = { ...downloads.peek(), [model]: { model, status: 'starting', completed: 0, total: 0 } };
}
