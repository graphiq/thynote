// Decim's lines for the quiet moments: empty states, greetings and toasts.
// They never go through a model, so his real answers stay plain and the
// evals don't change. Each moment rotates, and never repeats itself twice
// in a row.
import { ASSISTANT } from './assistant';
import { clock } from './time';

const LINES = {
  tasksClear: ['Nothing left. Enjoy it.', 'All clear. Suspiciously productive.', "Done. I'll pretend I'm not impressed."],
  trashEmpty: ['Empty. As it should be.', 'Nothing here. Everything you deleted is gone.'],
  restored: ['Restored. What was there is in the history.', 'Back as it was. Nothing is ever really gone.'],
};

const last = new Map<string, string>();

function pick(key: string, pool: string[]): string {
  const fresh = pool.filter((l) => l !== last.get(key));
  const line = fresh[Math.floor(Math.random() * fresh.length)] ?? pool[0];
  last.set(key, line);
  return line;
}

export const say = (moment: keyof typeof LINES) => pick(moment, LINES[moment]);

/** What he says when the pane opens: the class that's on, else the hour. */
export function greeting(block?: { title: string; folder: string } | null, now = new Date()): string {
  const hour = now.getHours();
  if (block?.title) {
    const on = [`You're in ${block.title}. I'll keep quiet.`];
    if (block.folder) on.push(`${block.title} is on. New notes go to ${block.folder}.`);
    return pick('class', on);
  }
  if (hour < 5) return pick('late', ['Late one.', 'Still here. So am I.', `It's ${clock(now.getTime())}. Make it quick.`]);
  if (hour < 11) return pick('early', ['Early. Good.', 'Morning. What are we judging today?']);
  return pick('day', [`I'm ${ASSISTANT}.`, `${ASSISTANT}. Listening.`]);
}
