// What the user is doing right now, from their schedule and calendars.
// Refreshed each minute and when the window regains focus.
import { signal } from '@preact/signals';
import { Schedule, type schedule } from '../lib/api';

export const activeContext = signal<schedule.Context | null>(null);

export async function refreshContext() {
  try {
    activeContext.value = (await Schedule.Active()) ?? null;
  } catch {
    activeContext.value = null; // a nicety; never surface an error for it
  }
}

window.setInterval(() => void refreshContext(), 60_000);
window.addEventListener('focus', () => void refreshContext());
