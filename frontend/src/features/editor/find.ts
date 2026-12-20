// Find in note (Ctrl+F): highlights every match as a decoration (the text
// and selection are untouched), tracks the current one, and scrolls to it.
// Matching is case-insensitive and works across formatting ("heap" inside
// "**hea**p" still matches), within a paragraph.
import { signal, type Signal } from '@preact/signals';
import { Extension, type Editor } from '@tiptap/core';
import type { Node as PMNode } from '@tiptap/pm/model';
import { Plugin, PluginKey, type EditorState } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';

type Match = { from: number; to: number };
type FindState = { query: string; matches: Match[]; index: number; deco: DecorationSet };

const key = new PluginKey<FindState>('find');

type FindUI = { open: boolean; query: string; count: number; index: number };
const closed: FindUI = { open: false, query: '', count: 0, index: 0 };

/** What an editor's find bar shows. */
export const findUI = (editor: Editor): Signal<FindUI> => editor.storage.find.ui;

declare module '@tiptap/core' {
  interface Storage {
    find: { ui: Signal<FindUI> };
  }
}

/** A query to run when the next note opens (set by Ctrl+K for word matches). */
export const pendingFind = signal<string | null>(null);

function findMatches(doc: PMNode, query: string): Match[] {
  const q = query.toLowerCase();
  if (!q) return [];
  const out: Match[] = [];
  doc.descendants((block, blockPos) => {
    if (!block.isTextblock) return true;
    // Flatten the block's text, remembering where each character lives.
    let text = '';
    const at: number[] = [];
    block.forEach((child, offset) => {
      const start = blockPos + 1 + offset;
      if (child.isText) {
        for (let i = 0; i < child.text!.length; i++) at.push(start + i);
        text += child.text!;
      } else {
        at.push(start); // an inline node (e.g. a mention) is one opaque character
        text += '￼';
      }
    });
    const lower = text.toLowerCase();
    for (let i = lower.indexOf(q); i >= 0; i = lower.indexOf(q, i + q.length)) {
      out.push({ from: at[i], to: at[i + q.length - 1] + 1 });
    }
    return false;
  });
  return out;
}

function build(doc: PMNode, query: string, index: number): FindState {
  const matches = findMatches(doc, query);
  const i = matches.length ? Math.min(Math.max(index, 0), matches.length - 1) : 0;
  const deco = DecorationSet.create(
    doc,
    matches.map((m, n) => Decoration.inline(m.from, m.to, { class: n === i ? 'find-match find-current' : 'find-match' })),
  );
  return { query, matches, index: i, deco };
}

export const Find = Extension.create({
  name: 'find',
  addStorage: () => ({ ui: signal(closed) }),
  addProseMirrorPlugins() {
    return [
      new Plugin<FindState>({
        key,
        state: {
          init: () => ({ query: '', matches: [], index: 0, deco: DecorationSet.empty }),
          apply(tr, prev) {
            const meta = tr.getMeta(key) as { query?: string; index?: number } | undefined;
            if (!meta && !tr.docChanged) return prev;
            const query = meta?.query ?? prev.query;
            if (!query) return { query: '', matches: [], index: 0, deco: DecorationSet.empty };
            return build(tr.doc, query, meta?.index ?? prev.index);
          },
        },
        props: { decorations: (state) => key.getState(state)?.deco },
      }),
    ];
  },
});

/** The match the find bar is on, if any. */
export function currentMatch(state: EditorState): Match | undefined {
  const s = key.getState(state);
  return s?.matches[s.index];
}

function sync(editor: Editor) {
  const s = key.getState(editor.state)!;
  const ui = findUI(editor);
  ui.value = { ...ui.peek(), query: s.query, count: s.matches.length, index: s.index };
  // Bring the current match into view once the decoration is painted.
  requestAnimationFrame(() => editor.view.dom.querySelector('.find-current')?.scrollIntoView({ block: 'center', behavior: 'smooth' }));
}

/** Search for query; returns how many matches there are. */
export function setFind(editor: Editor, query: string, index = 0): number {
  editor.view.dispatch(editor.state.tr.setMeta(key, { query, index }));
  sync(editor);
  return key.getState(editor.state)!.matches.length;
}

/** Move to the next (1) or previous (-1) match, wrapping around. */
export function stepFind(editor: Editor, dir: 1 | -1) {
  const s = key.getState(editor.state)!;
  if (!s.matches.length) return;
  setFind(editor, s.query, (s.index + dir + s.matches.length) % s.matches.length);
}

/** Close: clear highlights and leave the cursor at the current match. */
export function closeFind(editor: Editor, keepCursor = true) {
  const s = key.getState(editor.state)!;
  const m = s.matches[s.index];
  editor.view.dispatch(editor.state.tr.setMeta(key, { query: '' }));
  findUI(editor).value = closed;
  if (keepCursor && m) editor.chain().focus().setTextSelection(m.to).run();
}

/**
 * Show where a search hit matched: the whole query if it appears, else its
 * longest word that does. Returns false when nothing in the note matches.
 */
export function revealQuery(editor: Editor, query: string): boolean {
  const tries = [query.trim(), ...query.split(/\s+/).filter((w) => w.length > 2).sort((a, b) => b.length - a.length)];
  for (const t of tries) {
    if (t && setFind(editor, t) > 0) {
      findUI(editor).value = { ...findUI(editor).peek(), open: true };
      return true;
    }
  }
  setFind(editor, '');
  return false;
}
