// Markdown for the assistant's replies: tables, headings, lists, quotes,
// code (highlighted), links and math. Built on markdown-it in safe mode:
// raw HTML in a reply is shown as text, never run.
//
// Math ($…$, $$…$$, \(…\), \[…\]) is only marked up here; KaTeX (a large
// library) loads the first time a reply actually contains math.
import MarkdownIt from 'markdown-it';
import { mathPlugin } from './markdown-math';
import { lowlight } from '../features/editor/codeblock';

type Hast = { type: string; value?: string; tagName?: string; properties?: { className?: string[] }; children?: Hast[] };

const escapeHtml = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

// lowlight returns a syntax tree; it only uses text and <span class="…">.
function hastToHtml(n: Hast): string {
  if (n.type === 'text') return escapeHtml(n.value ?? '');
  const inner = (n.children ?? []).map(hastToHtml).join('');
  if (n.type === 'element') return `<span class="${escapeHtml((n.properties?.className ?? []).join(' '))}">${inner}</span>`;
  return inner;
}

const md: MarkdownIt = new MarkdownIt({
  html: false, // a model can't inject markup
  linkify: true,
  typographer: false,
  highlight(code, lang) {
    try {
      const tree = lang && lowlight.registered(lang) ? lowlight.highlight(lang, code) : lowlight.highlightAuto(code);
      return hastToHtml(tree as unknown as Hast);
    } catch {
      return ''; // markdown-it escapes it itself
    }
  },
});

md.use(mathPlugin); // marks formulas up; typesetMath fills them in

export function renderMarkdown(text: string): string {
  return md.render(text);
}

let katex: Promise<typeof import('katex')['default']> | null = null;

/** Typeset any math placeholders inside root (loads KaTeX on first use). */
export async function typesetMath(root: HTMLElement) {
  const spans = root.querySelectorAll<HTMLElement>('.math-tex:not([data-done])');
  if (!spans.length) return;
  katex ??= Promise.all([import('katex'), import('katex/dist/katex.min.css')]).then(([m]) => m.default);
  const k = await katex;
  spans.forEach((el) => {
    try {
      k.render(el.textContent ?? '', el, { displayMode: el.dataset.display === '1', throwOnError: false, output: 'htmlAndMathml' });
    } catch {
      /* leave the source visible */
    }
    el.dataset.done = '1';
  });
}
