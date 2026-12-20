// Sums as you type: after "450+80=" the answer shows faintly at the cursor,
// and Tab writes it. Until then it's only a decoration, so it's never saved,
// searched or synced. A sum it can't answer says why instead.
import { Extension } from '@tiptap/core';
import { closeHistory } from '@tiptap/pm/history';
import type { ResolvedPos } from '@tiptap/pm/model';
import { Plugin, type EditorState } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';
import { calculate, type Answer } from '../../lib/calc';
import { inFormula } from './math';

/** The text before the cursor as a sum reads it: a real superscript is a power. */
function textBefore($at: ResolvedPos): string {
  let text = '';
  $at.parent.cut(0, $at.parentOffset).forEach((n) => {
    const has = (mark: string) => n.marks.some((m) => m.type.name === mark);
    if (n.type.name === 'hardBreak') text += '\n';
    else if (!n.isText || has('code') || has('subscript')) text += '\uFFFC'; // can't be part of one
    else text += has('superscript') ? `^(${n.text})` : n.text;
  });
  return text;
}

/** The answer to the sum the cursor is right after, if it has none yet. */
function answer({ selection, doc }: EditorState): Answer | null {
  const { $from: $at, empty } = selection;
  const { parent, parentOffset } = $at;
  if (!empty || !parent.isTextblock || parent.type.spec.code) return null;
  // Runs on every keystroke, and nearly all of them stop here.
  if (!/= ?$/.test(doc.textBetween(Math.max($at.start(), $at.pos - 2), $at.pos, '', '\uFFFC'))) return null;
  if (/^(\S|\s+\d)/.test(parent.textBetween(parentOffset, parent.content.size, '', '\uFFFC'))) return null;
  if (inFormula($at)) return null;
  return calculate(textBefore($at).replace(/= ?$/, ''));
}

function ghost({ text, failed }: Answer) {
  return () => {
    const el = document.createElement('span');
    el.className = failed ? 'sum-answer sum-failed' : 'sum-answer';
    el.textContent = text;
    return el;
  };
}

export const Sums = Extension.create({
  name: 'sums',
  priority: 1000, // Tab: before lists, which indent with it
  addProseMirrorPlugins() {
    const { editor } = this;
    return [
      new Plugin({
        props: {
          decorations(state) {
            const found = editor.isFocused && answer(state);
            if (!found) return null;
            return DecorationSet.create(state.doc, [Decoration.widget(state.selection.from, ghost(found), { side: 1, key: found.text })]);
          },
          handleKeyDown(view, e) {
            if (e.key !== 'Tab' || e.shiftKey || e.ctrlKey || e.altKey || e.metaKey) return false;
            const found = answer(view.state);
            if (!found || found.failed) return false;
            view.dispatch(closeHistory(view.state.tr).insertText(found.text).scrollIntoView()); // an undo step of its own
            return true;
          },
        },
      }),
    ];
  },
});
