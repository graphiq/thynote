// The open note as one self-contained HTML page, for the PDF, the web page and
// the preview. It starts from what the editor shows, so formulas, code colours
// and right-to-left lines look as they do in the app, and it carries its own
// fonts and pictures: it needs neither thynote nor a connection.
import type { Editor } from '@tiptap/core';
import { mix } from '../../lib/color';
import { PRESETS, tokens } from '../../lib/theme';

export type Look = 'paper' | 'app';
export type Size = 'A4' | 'Letter';

/** In CSS pixels, 96 to the inch. */
export const PAGE: Record<Size, { width: number; height: number; css: string }> = {
  A4: { width: 794, height: 1123, css: '210mm 297mm' },
  Letter: { width: 816, height: 1056, css: '8.5in 11in' },
};
export const MARGIN = 68; // 18 mm

const MAX_PICTURE = 2000; // pixels across: sharp in print, without 12 MB photos

export async function buildDocument(editor: Editor, title: string, look: Look, size: Size): Promise<string> {
  const body = await cloneNote(editor);
  const [css, fonts] = [noteRules(), await loadedFonts()];
  const t = escapeHtml(title.trim());
  return `<!doctype html>
<html lang="${escapeHtml(navigator.language)}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:; img-src data:">
<title>${t || 'Untitled'}</title>
<style>
${fonts}
${css}
${colours(look)}
${pageRules(size)}
</style>
</head>
<body>
<main>
${t ? `<h1 class="doc-title" dir="auto">${t}</h1>` : ''}
<div class="prose">${body}</div>
</main>
</body>
</html>`;
}

// The note --------------------------------------------------------------------

async function cloneNote(editor: Editor): Promise<string> {
  const root = editor.view.dom.cloneNode(true) as HTMLElement;
  root.querySelectorAll('.math-source, .media-handle').forEach((e) => e.remove());
  // Ticks live in a property, which HTML text doesn't carry.
  root.querySelectorAll<HTMLInputElement>('input[type=checkbox]').forEach((e) => {
    e.toggleAttribute('checked', e.checked);
    e.disabled = true;
  });

  // Media: the figures are in the same order as the note's media blocks.
  const media: { kind: string; name: string }[] = [];
  editor.state.doc.descendants((n) => {
    if (n.type.name === 'media') media.push({ kind: n.attrs.kind as string, name: (n.attrs.name as string) || '' });
  });
  await Promise.all(
    [...root.querySelectorAll<HTMLElement>('figure.media')].map(async (figure, i) => {
      const { kind, name } = media[i] ?? { kind: 'file', name: '' };
      const img = figure.querySelector('img');
      const src = kind === 'image' && img ? await picture(img.getAttribute('src')!).catch(() => null) : null;
      if (src) {
        img!.src = src;
        img!.removeAttribute('loading');
        return;
      }
      // Sound, video and other files can't be in a page: say what was there.
      figure.dataset.kind = 'file';
      figure.style.width = '';
      figure.replaceChildren(card(name || 'File'));
    }),
  );

  for (const e of root.querySelectorAll('*')) {
    for (const a of ['contenteditable', 'draggable', 'data-src', 'data-placeholder', 'spellcheck', 'title', 'role', 'tabindex']) e.removeAttribute(a);
    e.classList.remove('is-selected', 'is-editor-empty', 'is-empty', 'find-match', 'find-current', 'ProseMirror-selectednode');
  }
  // The editor keeps an empty line at the end to type on.
  while (root.lastElementChild?.matches('p') && !root.lastElementChild.textContent && !root.lastElementChild.querySelector('img')) root.lastElementChild.remove();
  return root.innerHTML;
}

function card(name: string): HTMLElement {
  const box = document.createElement('div');
  box.className = 'media-file';
  const ext = document.createElement('span');
  ext.className = 'media-file-ext';
  ext.textContent = (name.includes('.') ? name.split('.').pop()! : 'file').slice(0, 4);
  const label = document.createElement('span');
  label.className = 'media-file-name';
  label.textContent = name;
  box.append(ext, label);
  return box;
}

/** A picture as a data URL, made smaller if it's larger than print needs. */
async function picture(src: string): Promise<string> {
  const res = await fetch(src);
  if (!res.ok) throw new Error(res.statusText);
  const blob = await res.blob();
  if (blob.type !== 'image/svg+xml' && blob.type !== 'image/gif') {
    const bitmap = await createImageBitmap(blob).catch(() => null);
    const scale = bitmap ? MAX_PICTURE / Math.max(bitmap.width, bitmap.height) : 1;
    if (bitmap && scale < 1) {
      const c = document.createElement('canvas');
      c.width = Math.round(bitmap.width * scale);
      c.height = Math.round(bitmap.height * scale);
      c.getContext('2d')!.drawImage(bitmap, 0, 0, c.width, c.height);
      // JPEG has no transparency: only for what was one already.
      return blob.type === 'image/jpeg' ? c.toDataURL('image/jpeg', 0.88) : c.toDataURL('image/png');
    }
  }
  return dataURL(blob);
}

function dataURL(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(r.result as string);
    r.onerror = () => reject(r.error);
    r.readAsDataURL(blob);
  });
}

// Its looks -------------------------------------------------------------------

function* appRules(): Generator<[CSSRule, CSSStyleSheet]> {
  for (const sheet of document.styleSheets) for (const rule of sheet.cssRules) yield [rule, sheet];
}

/** The app's own rules for what's in a note, so there's one place to style it. */
function noteRules(): string {
  const out: string[] = [];
  for (const [rule] of appRules()) {
    if (rule instanceof CSSStyleRule && /^:root$|\.prose|\.math|\.katex|\.media|\.note-mention/.test(rule.selectorText)) out.push(rule.cssText);
  }
  return out.join('\n');
}

/** The fonts the app has had to load, which are those this note can need. */
async function loadedFonts(): Promise<string> {
  await document.fonts.ready;
  const id = (family: string, weight: string, style: string, range: string) =>
    [family.replace(/["']/g, ''), weight || 'normal', style || 'normal', range || 'U+0-10FFFF'].join('|').replace(/\s/g, '').toLowerCase().replace(/\|400\|/, '|normal|').replace(/\|700\|/, '|bold|');
  const loaded = new Set([...document.fonts].filter((f) => f.status === 'loaded').map((f) => id(f.family, f.weight, f.style, f.unicodeRange)));
  const faces: Promise<string>[] = [];
  for (const [rule, sheet] of appRules()) {
    if (!(rule instanceof CSSFontFaceRule)) continue;
    const get = (p: string) => rule.style.getPropertyValue(p);
    if (!loaded.has(id(get('font-family'), get('font-weight'), get('font-style'), get('unicode-range')))) continue;
    const url = /url\(["']?([^"')]+)/.exec(get('src'))?.[1]; // woff2 comes first
    if (!url) continue;
    faces.push(
      fetch(new URL(url, sheet.href ?? location.href))
        .then((r) => r.blob())
        .then(dataURL)
        .then((data) => {
          const range = get('unicode-range');
          return `@font-face { font-family: ${get('font-family')}; font-weight: ${get('font-weight') || 'normal'}; font-style: ${get('font-style') || 'normal'}; ${range ? `unicode-range: ${range}; ` : ''}src: url(${data}); }`;
        })
        .catch(() => ''),
    );
  }
  return (await Promise.all(faces)).join('\n');
}

/** The theme's tokens as they are now, or the same accent in ink on white. */
function colours(look: Look): string {
  const now = document.documentElement.style;
  const vars: Record<string, string> = {};
  for (const name of now) if (name.startsWith('--')) vars[name] = now.getPropertyValue(name);
  if (look === 'paper') {
    const accent = vars['--accent'] || PRESETS[0].accent;
    Object.assign(vars, tokens({ bg: '#ffffff', text: '#1f1b1d', accent: mix(accent, '#1f1b1d', 0.45) }));
  }
  return `:root { ${Object.entries(vars).map(([k, v]) => `${k}: ${v};`).join(' ')} }`;
}

const pageRules = (size: Size) => `
*, *::before, *::after { box-sizing: border-box; animation: none !important; transition: none !important; }
@page { size: ${PAGE[size].css}; margin: ${MARGIN}px; background: var(--bg); }
html { background: var(--bg); -webkit-print-color-adjust: exact; print-color-adjust: exact; }
body { margin: 0; color: var(--text); font-family: var(--font-note); line-height: 1.6; -webkit-font-smoothing: antialiased; }
main { display: block; }
.doc-title { margin: 0 0 0.7em; font-size: calc(var(--note-size) * 1.9); font-weight: 750; line-height: 1.2; letter-spacing: -0.02em; overflow-wrap: anywhere; }
.prose { min-height: 0; overflow-wrap: anywhere; orphans: 2; widows: 2; }
.prose > * + * { margin-top: 0.55em; }
.prose h1, .prose h2, .prose h3 { margin: 1.3em 0 0.15em; }
.doc-title, .prose h1, .prose h2, .prose h3 { break-after: avoid; break-inside: avoid; }
.prose figure.media, .prose .math-display, .prose pre, .prose li > p { break-inside: avoid; }
.prose pre { white-space: pre-wrap; }
.prose input { pointer-events: none; opacity: 1; }
.prose .note-mention, .prose .math { cursor: auto; }
.prose .math-display { overflow: visible; }
.media img { max-height: ${PAGE[size].height - 2 * MARGIN - 8}px; object-fit: contain; object-position: left; background: none; }
@media screen { main { max-width: 760px; margin: 0 auto; padding: 48px 24px 96px; } }
`;

const escapeHtml = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

// The preview -----------------------------------------------------------------

const PREVIEW = 'thynote-preview';

/**
 * Lays the page out in an iframe the size of one sheet, each sheet a column
 * beside the last: the same engine breaks columns where it breaks pages.
 * Returns how many there are.
 */
export function layOutPages(doc: Document, size: Size): number {
  const { width, height } = PAGE[size];
  doc.getElementById(PREVIEW)?.remove();
  const style = doc.createElement('style');
  style.id = PREVIEW;
  style.textContent = `
html, body { overflow: hidden; height: 100%; }
main { position: absolute; top: ${MARGIN}px; left: ${MARGIN}px; width: ${width - 2 * MARGIN}px; max-width: none; height: ${height - 2 * MARGIN}px;
  margin: 0; padding: 0; columns: auto ${width - 2 * MARGIN}px; column-gap: ${2 * MARGIN}px; column-fill: auto; }`;
  doc.head.append(style);
  const main = doc.querySelector('main')!;
  shrinkWideFormulas(doc);
  return Math.max(1, Math.round((main.scrollWidth + 2 * MARGIN) / width));
}

export function showPage(doc: Document, size: Size, page: number) {
  doc.querySelector('main')!.style.transform = page ? `translateX(${-page * PAGE[size].width}px)` : '';
}

/** In the app a wide formula scrolls; paper can't, so it gets smaller. */
function shrinkWideFormulas(doc: Document) {
  for (const el of doc.querySelectorAll<HTMLElement>('.math-display')) {
    el.style.fontSize = '';
    const wide = el.querySelector<HTMLElement>('.katex-html');
    if (!wide) continue;
    const range = doc.createRange();
    range.selectNodeContents(wide);
    const ratio = el.clientWidth / range.getBoundingClientRect().width;
    if (ratio < 1) el.style.fontSize = `${Math.floor(ratio * 98)}%`;
  }
}

/** The previewed page, formulas fitted, without what was only for the preview. */
export function documentHTML(doc: Document): string {
  const root = doc.documentElement.cloneNode(true) as HTMLElement;
  root.querySelector(`#${PREVIEW}`)?.remove();
  root.querySelector('main')?.removeAttribute('style');
  return `<!doctype html>\n${root.outerHTML}`;
}
