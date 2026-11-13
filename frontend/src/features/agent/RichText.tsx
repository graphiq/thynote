// The assistant's replies, rendered as full Markdown (lib/markdown.ts):
// tables, headings, lists, quotes, highlighted code, links and math.
// Afterwards, titles of notes the assistant touched become links, every
// block gets automatic text direction (Arabic reads right to left), and web
// links open in the browser instead of replacing the app.
import { useLayoutEffect, useMemo, useRef } from 'preact/hooks';
import { BrowserOpenURL } from '../../../wailsjs/runtime/runtime';
import type { agent } from '../../lib/api';
import { renderMarkdown, typesetMath } from '../../lib/markdown';
import { openNote } from '../../state/notes';
import { linker } from './noteLinks';

const BLOCKS = 'p, li, h1, h2, h3, h4, h5, h6, blockquote, td, th';
// Never turn text inside these into note links.
const NO_LINKS = 'a, code, pre, .math-tex, .katex, button';

export function RichText({ text, refs }: { text: string; refs?: agent.Ref[] }) {
  const ref = useRef<HTMLDivElement>(null);
  const html = useMemo(() => renderMarkdown(text), [text]);

  useLayoutEffect(() => {
    const root = ref.current;
    if (!root) return;
    root.querySelectorAll<HTMLElement>(BLOCKS).forEach((el) => (el.dir = 'auto'));
    root.querySelectorAll<HTMLElement>('pre').forEach((el) => (el.dir = 'ltr'));
    linkNotes(root, refs);
    void typesetMath(root);
  }, [html, refs]);

  const onClick = (e: MouseEvent) => {
    const target = e.target as HTMLElement;
    const note = target.closest<HTMLElement>('[data-note-id]');
    if (note) {
      e.preventDefault();
      return void openNote(note.dataset.noteId!);
    }
    const a = target.closest<HTMLAnchorElement>('a[href]');
    if (a) {
      e.preventDefault(); // navigating would replace the app itself
      if (/^(https?:|mailto:)/i.test(a.href)) BrowserOpenURL(a.href);
    }
  };

  return <div class="rich" ref={ref} onClick={onClick} dangerouslySetInnerHTML={{ __html: html }} />;
}

/** Replace mentions of touched notes' titles (first mention each) with link buttons. */
function linkNotes(root: HTMLElement, refs: agent.Ref[] | undefined) {
  const links = linker(refs);
  if (!links) return;
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
    acceptNode: (n) => (n.parentElement?.closest(NO_LINKS) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
  });
  const texts: Text[] = [];
  for (let n = walker.nextNode(); n; n = walker.nextNode()) texts.push(n as Text);
  for (const t of texts) {
    const parts = links.split(t.data);
    if (parts.length === 1 && typeof parts[0] === 'string') continue;
    const frag = document.createDocumentFragment();
    for (const p of parts) {
      if (typeof p === 'string') frag.append(p);
      else {
        // A link, not a button: buttons don't wrap with the text around them.
        const a = document.createElement('a');
        a.className = 'note-link';
        a.href = '#';
        a.title = 'Open note';
        a.dataset.noteId = p.id;
        a.textContent = p.title;
        frag.append(a);
      }
    }
    t.replaceWith(frag);
  }
}
