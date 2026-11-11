// Finding notes to link or mention: recent notes for an empty query,
// otherwise the same hybrid search as Ctrl+K (words and meaning).
import { Notes, Search } from './api';

export type NoteHit = { id: string; title: string; folder: string };

export async function searchNotes(query: string, limit: number, exclude?: string): Promise<NoteHit[]> {
  const q = query.trim();
  const found = q
    ? ((await Search.Search(q, limit + 1)) ?? []).map((h) => ({ id: h.noteId, title: h.title, folder: h.folder }))
    : ((await Notes.Recent(limit + 1)) ?? []).map((n) => ({ id: n.id, title: n.title, folder: n.folder }));
  return found.filter((n) => n.id !== exclude).slice(0, limit);
}
