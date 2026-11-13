// Right-to-left support: every block (paragraph, heading, list, quote, task)
// takes the direction of its first letter, so Arabic reads right to left and
// English left to right, even mixed in one note. Lists and quotes need this
// too, so their bullets, checkboxes and rules move to the right side.
// Decorations only: nothing is stored in the note. Code always stays LTR.
import { Extension } from '@tiptap/core';
import type { Node as PMNode } from '@tiptap/pm/model';
import { Plugin, PluginKey } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';

// The first strongly-directional character decides, as in Unicode's bidi rules.
const STRONG = /[A-Za-zÀ-ʯͰ-ϿЀ-ԯ]|([֐-ࣿיִ-﷿ﹰ-ﻼ])/;

export function textDir(text: string): 'rtl' | 'ltr' | null {
  const m = STRONG.exec(text);
  return m ? (m[1] ? 'rtl' : 'ltr') : null;
}

function decorate(doc: PMNode): DecorationSet {
  const decos: Decoration[] = [];
  doc.descendants((node, pos) => {
    if (!node.isBlock) return false;
    if (node.type.name === 'codeBlock') return false;
    const dir = textDir(node.textContent);
    // RTL is marked explicitly; LTR is the page default, but set it inside an
    // RTL list so an English item doesn't inherit right-to-left.
    if (dir) decos.push(Decoration.node(pos, pos + node.nodeSize, { dir }));
    return !node.isTextblock;
  });
  return DecorationSet.create(doc, decos);
}

const key = new PluginKey<DecorationSet>('direction');

export const Direction = Extension.create({
  name: 'direction',
  addProseMirrorPlugins() {
    return [
      new Plugin<DecorationSet>({
        key,
        state: {
          init: (_, state) => decorate(state.doc),
          apply: (tr, prev) => (tr.docChanged ? decorate(tr.doc) : prev),
        },
        props: { decorations: (state) => key.getState(state) },
      }),
    ];
  },
});
