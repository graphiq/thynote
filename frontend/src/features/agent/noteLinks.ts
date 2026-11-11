// Turning note titles in an assistant reply into links. The notes come
// from what the tools actually touched (agent.Ref), so the model spends no
// tokens on ids and can't link to a note that doesn't exist.
import type { agent } from '../../lib/api';

export type NoteLink = { id: string; title: string };

const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** A matcher for the given notes' titles; each note is linked once, at its first mention. */
export function linker(refs: agent.Ref[] | undefined) {
  const notes = (refs ?? [])
    .filter((r) => r.title.trim().length >= 3)
    .map((r) => ({ id: r.noteId, title: r.title.trim() }))
    .sort((a, b) => b.title.length - a.title.length); // "Lab 3: pendulum" before "Lab"
  if (!notes.length) return null;
  // Whole-word matches only, so "Heaps" doesn't light up inside "Heapsort".
  const re = new RegExp(`(?<![\\p{L}\\p{N}])(${notes.map((n) => escape(n.title)).join('|')})(?![\\p{L}\\p{N}])`, 'giu');
  const used = new Set<string>();
  return {
    /** Split text into plain strings and links. */
    split(text: string): (string | NoteLink)[] {
      const out: (string | NoteLink)[] = [];
      let last = 0;
      for (const m of text.matchAll(re)) {
        const note = notes.find((n) => n.title.toLowerCase() === m[1].toLowerCase());
        if (!note || used.has(note.id)) continue;
        used.add(note.id);
        if (m.index! > last) out.push(text.slice(last, m.index));
        out.push({ id: note.id, title: m[1] });
        last = m.index! + m[1].length;
      }
      if (last < text.length) out.push(text.slice(last));
      return out;
    },
  };
}

const order: Record<string, number> = { created: 0, changed: 1, read: 2, found: 3 };

/**
 * Notes worth a card under the reply: everything created, changed or read,
 * plus search results the reply actually mentions (not every hit).
 */
export function cardRefs(refs: agent.Ref[] | undefined, reply: string): agent.Ref[] {
  const text = reply.toLowerCase();
  return (refs ?? [])
    .filter((r) => r.role !== 'found' || (r.title.trim().length >= 3 && text.includes(r.title.trim().toLowerCase())))
    .sort((a, b) => order[a.role] - order[b.role]);
}
