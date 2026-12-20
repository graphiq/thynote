// Calculator-style exponents and indices, formatted as you type:
//   R^2␣  → R²       x^n␣ → xⁿ       2^{n+1}␣ → 2ⁿ⁺¹ (braces group)
//   H_2␣  → H₂       a_n␣ → aₙ
// They become real superscript/subscript formatting, not $…$ syntax
// (inside which nothing is converted: math.ts draws that).
// Backspace straight after undoes the conversion.
import { InputRule } from '@tiptap/core';
import { Subscript as BaseSubscript } from '@tiptap/extension-subscript';
import { Superscript as BaseSuperscript } from '@tiptap/extension-superscript';
import type { MarkType } from '@tiptap/pm/model';
import { inFormula } from './math';

// After ^: a {group}, or a run of letters/digits, optionally signed (e^-x).
const SUP = /(\S)\^(\{[^{}\s][^{}]*\}|[-+−]?[\p{L}\p{N}]+)\s$/u;
// After _: digits, or a single letter, so snake_case words are left alone.
const SUB = /([\p{L}\p{N})\]])_(\{[^{}\s][^{}]*\}|\p{N}+|\p{L})\s$/u;

/** Replace "^2 " (or "_2 ") after the base with "2" in the mark, then the space. */
function scriptRule(find: RegExp, mark: () => MarkType) {
  return new InputRule({
    find,
    handler: ({ state, range, match }) => {
      if (inFormula(state.doc.resolve(range.from))) return null; // LaTeX keeps its ^ and _
      const [, base, raw] = match;
      const text = raw.startsWith('{') ? raw.slice(1, -1) : raw;
      const type = mark();
      const from = range.from + base.length; // where ^ or _ starts
      const tr = state.tr;
      // Keep any other formatting already on the text (bold, italic…).
      const marks = state.doc.resolve(from).marks().filter((m) => m.type !== type);
      tr.replaceWith(from, range.to, [state.schema.text(text, [...marks, type.create()]), state.schema.text(' ', marks)]);
      tr.removeStoredMark(type);
    },
  });
}

const noShortcuts = {
  // Their default Ctrl+, / Ctrl+. would clash with thynote's own shortcuts.
  addKeyboardShortcuts: () => ({}),
};

export const Superscript = BaseSuperscript.extend({
  ...noShortcuts,
  addInputRules() {
    return [scriptRule(SUP, () => this.type)];
  },
});

export const Subscript = BaseSubscript.extend({
  ...noShortcuts,
  addInputRules() {
    return [scriptRule(SUB, () => this.type)];
  },
});
