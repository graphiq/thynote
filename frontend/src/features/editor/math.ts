// Formulas in a note, drawn by KaTeX: $…$ and \(…\) in a sentence, $$…$$ and
// \[…\] on a line of their own (or over several, with $$ above and below).
// Decorations only: the note keeps the text as typed, so search, the
// assistant, sync and export see what they always did. A formula turns back
// into text while the cursor is at it.
import { Extension } from '@tiptap/core';
import type { Node as PMNode, ResolvedPos } from '@tiptap/pm/model';
import { Plugin, PluginKey, Selection, TextSelection, type EditorState } from '@tiptap/pm/state';
import { Decoration, DecorationSet, type EditorView } from '@tiptap/pm/view';
import { drawMath } from '../../lib/markdown';
import { textDir } from './direction';
import { currentMatch } from './find';

type Formula = {
  from: number;
  to: number;
  edit: number; // where a click puts the cursor: before the closing $
  tex: string;
  display: boolean;
  blocks?: { from: number; to: number }[]; // the paragraphs, when it spans several
};
type MathState = { formulas: Formula[]; focused: boolean };

// Stands for anything that can't be part of a formula: `code`, a mention, or
// real superscript, which would otherwise read as plain digits.
const OPAQUE = '\uFFFC';

// \$ is a literal dollar. No lookbehind: older macOS web views don't parse it.
const FORMULA =
  /\\\$|\$\$([^\uFFFC]+?)\$\$|\\\[([^\uFFFC]+?)\\\]|\\\(([^\uFFFC]+?)\\\)|\$(?![\s$])((?:\\[^\n\uFFFC]|[^$\\\n\uFFFC])+)\$(?![\d$])/g;

// "$5 and 10$" is money. Keep in step with internal/notes/markdown.go.
const PRICE = /^\d[\d.,]*[kKmM]?\s+[A-Za-z]{2}/;

const MAX_LINES = 40; // of a formula over several paragraphs

function findInText(text: string): Omit<Formula, 'blocks'>[] {
  const out: Formula[] = [];
  FORMULA.lastIndex = 0;
  for (let m = FORMULA.exec(text); m; m = FORMULA.exec(text)) {
    const inline = m[4];
    const tex = m[1] ?? m[2] ?? m[3] ?? inline;
    if (tex === undefined) continue; // \$
    if (!tex.trim() || (inline && (/\s$/.test(inline) || PRICE.test(inline)))) {
      FORMULA.lastIndex = m.index + 1;
      continue;
    }
    const to = m.index + m[0].length;
    out.push({ from: m.index, to, edit: to - (inline ? 1 : 2), tex, display: (m[1] ?? m[2]) !== undefined });
  }
  return out;
}

/** A block's text, one character per position, so offsets are positions. */
function flatten(block: PMNode): string {
  let text = '';
  block.forEach((n) => {
    if (n.type.name === 'hardBreak') text += '\n';
    else if (!n.isText || n.marks.some((m) => /^(code|superscript|subscript)$/.test(m.type.name))) text += OPAQUE.repeat(n.nodeSize);
    else text += n.text;
  });
  return text;
}

/** A formula that opens in parent's child i and closes in a later one. */
function findAcross(parent: PMNode, i: number, start: number): { formula: Formula; last: number } | null {
  const first = flatten(parent.child(i));
  const open = first.trimStart().slice(0, 2);
  if (open !== '$$' && open !== '\\[') return null;
  const close = open === '$$' ? '$$' : '\\]';
  const lines = [first.trimStart().slice(2)];
  if (lines[0].includes(close)) return null;
  const blocks = [{ from: start, to: start + parent.child(i).nodeSize }];
  for (let j = i + 1; j < Math.min(parent.childCount, i + MAX_LINES); j++) {
    const node = parent.child(j);
    if (node.type.name !== 'paragraph') return null;
    const at = blocks[blocks.length - 1].to;
    blocks.push({ from: at, to: at + node.nodeSize });
    const text = flatten(node);
    const end = text.indexOf(close);
    if (end < 0) {
      lines.push(text);
      continue;
    }
    lines.push(text.slice(0, end));
    const tex = lines.join('\n').trim();
    if (text.slice(end + 2).trim() || !tex || tex.includes(OPAQUE)) return null;
    return { formula: { from: start + 1, to: at + node.nodeSize - 1, edit: at + 1 + end, tex, display: true, blocks }, last: j };
  }
  return null;
}

function findFormulas(doc: PMNode): Formula[] {
  const out: Formula[] = [];
  const walk = (parent: PMNode, start: number) => {
    let at = start;
    for (let i = 0; i < parent.childCount; i++) {
      const node = parent.child(i);
      if (!node.isTextblock) walk(node, at + 1);
      else if (!node.type.spec.code && /\$|\\[([]/.test(node.textContent)) {
        const across = node.type.name === 'paragraph' ? findAcross(parent, i, at) : null;
        if (across) {
          out.push(across.formula);
          at = across.formula.blocks!.at(-1)!.to;
          i = across.last;
          continue;
        }
        const base = at + 1;
        for (const f of findInText(flatten(node))) out.push({ ...f, from: base + f.from, to: base + f.to, edit: base + f.edit });
      }
      at += node.nodeSize;
    }
  };
  walk(doc, 0);
  return out;
}

/** Whether what's typed at $pos is inside a formula, perhaps not closed yet. */
export function inFormula($pos: ResolvedPos): boolean {
  const before = flatten($pos.parent).slice(0, $pos.parentOffset);
  const done = findInText(before).at(-1)?.to ?? 0;
  if (/\$\$|\\[([]|(^|[^\\])\$(?![\s$]|\d[\d.,]*(\s|$))/.test(before.slice(done))) return true;
  if (!$pos.depth) return false;
  // Between a line that opens with $$ and the one that will close it.
  let marks = 0;
  const parent = $pos.node(-1);
  for (let i = 0; i < $pos.index(-1); i++) {
    if (!parent.child(i).type.spec.code) marks += parent.child(i).textContent.split('$$').length - 1;
  }
  return marks % 2 === 1;
}

const key = new PluginKey<MathState>('math');

/** Shown as text: the cursor is at it, a selection ends in it, or Ctrl+F is on it. */
function isOpen(f: Formula, state: EditorState, focused: boolean): boolean {
  const hit = currentMatch(state);
  if (hit && hit.from < f.to && hit.to > f.from) return true;
  if (!focused) return false;
  const { from, to, empty } = state.selection;
  if (empty) return from >= f.from && from <= f.to;
  return (from > f.from && from < f.to) || (to > f.from && to < f.to);
}

function draw(f: Formula) {
  return (view: EditorView, getPos: () => number | undefined) => {
    const el: HTMLElement = document.createElement(f.blocks ? 'div' : 'span');
    el.className = f.display ? 'math math-display' : 'math';
    drawMath(el, f.tex, f.display);
    el.addEventListener('mousedown', (e: MouseEvent) => {
      if (e.button !== 0) return;
      e.preventDefault();
      // The element outlives edits elsewhere in the note: look it up afresh.
      const at = getPos();
      const now = key.getState(view.state)!.formulas.find((x) => (x.blocks?.[0].from ?? x.from) === at);
      if (!now) return;
      view.focus();
      view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, now.edit)));
    });
    return el;
  };
}

function decorate(doc: PMNode, formulas: Formula[]): DecorationSet {
  const decos: Decoration[] = [];
  for (const f of formulas) {
    const spec = { side: -1, key: `${f.display} ${f.tex}`, ignoreSelection: true, stopEvent: () => true };
    decos.push(Decoration.widget(f.blocks?.[0].from ?? f.from, draw(f), spec));
    if (f.blocks) for (const b of f.blocks) decos.push(Decoration.node(b.from, b.to, { class: 'math-source' }));
    else decos.push(Decoration.inline(f.from, f.to, { class: 'math-source' }));
  }
  return DecorationSet.create(doc, decos);
}

/** The browser steps over hidden text, so the arrows have to be led into a formula. */
function enterWithArrow(view: EditorView, event: KeyboardEvent): boolean {
  const dir = ({ ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right' } as const)[event.key];
  const { $head, empty } = view.state.selection;
  if (!dir || !empty || event.shiftKey || event.ctrlKey || event.altKey || event.metaKey) return false;
  if (!$head.parent.isTextblock || !view.endOfTextblock(dir)) return false;
  const rtl = textDir($head.parent.textContent) === 'rtl';
  const forward = dir === 'down' || dir === (rtl ? 'left' : 'right');
  const next = Selection.findFrom(view.state.doc.resolve(forward ? $head.after() : $head.before()), forward ? 1 : -1, true);
  if (!next) return false;
  const f = key.getState(view.state)!.formulas.find((x) => x.display && next.from >= x.from && next.from <= x.to);
  if (!f || ($head.pos >= f.from && $head.pos <= f.to)) return false; // already in it: move as usual
  view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, forward ? f.from : f.to)).scrollIntoView());
  return true;
}

export const MathPreview = Extension.create({
  name: 'mathPreview',
  addProseMirrorPlugins() {
    // Redrawn only when the formulas, or which of them are open, changed.
    let last: { formulas: Formula[]; doc: PMNode; open: string; deco: DecorationSet } | null = null;
    return [
      new Plugin<MathState>({
        key,
        state: {
          init: (_, state) => ({ formulas: findFormulas(state.doc), focused: false }),
          apply(tr, prev) {
            // TipTap marks focus and blur on a transaction of their own.
            const focused = tr.getMeta('focus') ? true : tr.getMeta('blur') ? false : prev.focused;
            if (!tr.docChanged) return focused === prev.focused ? prev : { ...prev, focused };
            return { formulas: findFormulas(tr.doc), focused };
          },
        },
        props: {
          decorations(state) {
            const { formulas, focused } = key.getState(state)!;
            if (!formulas.length) return null;
            const shut = formulas.filter((f) => !isOpen(f, state, focused));
            const open = shut.map((f) => f.from).join();
            if (last?.formulas !== formulas || last.doc !== state.doc || last.open !== open) {
              last = { formulas, doc: state.doc, open, deco: decorate(state.doc, shut) };
            }
            return last.deco;
          },
          handleKeyDown: enterWithArrow,
        },
      }),
    ];
  },
});
