// Math in markdown-it: $…$ and \(…\) inline, $$…$$ and \[…\] as blocks.
// It only marks formulas up (<span class="math-tex">); lib/markdown.ts
// typesets them with KaTeX, loaded on first use. (markdown-it-texmath does
// this too, but it requires KaTeX eagerly, which put ~80 KB of it into
// every load of the app.)
import type MarkdownIt from 'markdown-it';
import type StateBlock from 'markdown-it/lib/rules_block/state_block.mjs';
import type StateInline from 'markdown-it/lib/rules_inline/state_inline.mjs';

const escapeHtml = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

export function mathPlugin(md: MarkdownIt) {
  md.inline.ruler.before('escape', 'math_inline', mathInline);
  md.block.ruler.before('fence', 'math_block', mathBlock, { alt: ['paragraph', 'blockquote', 'list'] });
  md.renderer.rules.math_inline = (tokens, i) => `<span class="math-tex">${escapeHtml(tokens[i].content)}</span>`;
  md.renderer.rules.math_block = (tokens, i) => `<div class="math-block"><span class="math-tex" data-display="1">${escapeHtml(tokens[i].content)}</span></div>\n`;
}

function mathInline(state: StateInline, silent: boolean): boolean {
  const src = state.src;
  const start = state.pos;
  let open: string, close: string;
  if (src.startsWith('\\(', start)) [open, close] = ['\\(', '\\)'];
  else if (src[start] === '$' && src[start + 1] !== '$') [open, close] = ['$', '$'];
  else return false;

  const from = start + open.length;
  if (open === '$') {
    // "$5 and $10" isn't math: no space right inside the dollars, no digit right after.
    if (/\s/.test(src[from] ?? ' ')) return false;
  }
  let end = src.indexOf(close, from);
  while (end > 0 && src[end - 1] === '\\') end = src.indexOf(close, end + 1); // \$ is a literal dollar
  if (end < 0 || end === from) return false;
  if (open === '$' && (/\s/.test(src[end - 1]) || /\d/.test(src[end + 1] ?? ''))) return false;

  if (!silent) {
    const token = state.push('math_inline', 'math', 0);
    token.content = src.slice(from, end);
    token.markup = open;
  }
  state.pos = end + close.length;
  return true;
}

function mathBlock(state: StateBlock, startLine: number, endLine: number, silent: boolean): boolean {
  const lineText = (n: number) => state.src.slice(state.bMarks[n] + state.tShift[n], state.eMarks[n]);
  const first = lineText(startLine).trim();
  let open: string, close: string;
  if (first.startsWith('$$')) [open, close] = ['$$', '$$'];
  else if (first.startsWith('\\[')) [open, close] = ['\\[', '\\]'];
  else return false;

  let body = first.slice(open.length);
  let line = startLine;
  let found = false;
  // Closed on the same line: $$ x^2 $$
  if (body.trimEnd().endsWith(close) && body.trim().length >= close.length) {
    body = body.trimEnd().slice(0, -close.length);
    found = true;
  } else {
    const parts = [body];
    for (line = startLine + 1; line < endLine; line++) {
      const t = lineText(line);
      if (t.trimEnd().endsWith(close)) {
        parts.push(t.trimEnd().slice(0, -close.length));
        found = true;
        break;
      }
      parts.push(t);
    }
    body = parts.join('\n');
  }
  if (!found) return false;
  if (silent) return true;
  const token = state.push('math_block', 'math', 0);
  token.block = true;
  token.content = body.trim();
  token.map = [startLine, line + 1];
  state.line = line + 1;
  return true;
}
