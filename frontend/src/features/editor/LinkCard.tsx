// The address of a link: add one to the selected text, change it, open it or
// remove it. Opened from the selection toolbar.
import { signal } from '@preact/signals';
import type { Editor } from '@tiptap/core';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { focusOnMount } from '../../lib/focus';
import { onEscape } from '../../lib/keys';
import { openLink, webAddress } from '../../lib/links';
import { placeCard } from './AskCard';
import type { BubbleState } from './Bubble';

export const linkTarget = signal<(BubbleState & { href: string }) | null>(null);

/** The selection without spaces at its ends: a double-click on Windows takes the one after the word. */
function words(ed: Editor) {
  const { from, to } = ed.state.selection;
  const text = ed.state.doc.textBetween(from, to, '\n', '\n');
  if (!text.trim()) return { from, to };
  return { from: from + text.match(/^ */)![0].length, to: to - text.match(/ *$/)![0].length };
}

/** The address of the link the selection is in, or '' if any of its text isn't in one. */
export function linkOn(ed: Editor): string {
  const { from, to } = words(ed);
  let href: string | undefined;
  ed.state.doc.nodesBetween(from, to, (n) => {
    if (n.isText) href = href === '' ? '' : (n.marks.find((m) => m.type.name === 'link')?.attrs.href ?? '');
  });
  return href ?? '';
}

/** Edit the link on the selection. A selection inside a link means all of it. */
export function editLink(ed: Editor, pos: BubbleState) {
  const href = linkOn(ed);
  ed.commands.setTextSelection(words(ed));
  if (href) ed.commands.extendMarkRange('link', { href });
  linkTarget.value = { ...pos, href };
}

export function LinkCard({ editor }: { editor: () => Editor | null }) {
  const t = linkTarget.value;
  return t ? <Card target={t} editor={editor} /> : null;
}

function Card({ target, editor }: { target: BubbleState & { href: string }; editor: () => Editor | null }) {
  const [url, setUrl] = useState(target.href);
  const [bad, setBad] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  const close = () => {
    linkTarget.value = null;
    editor()?.commands.focus();
  };
  useEffect(() => onEscape(close), []);
  useEffect(() => {
    const outside = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && (linkTarget.value = null);
    window.addEventListener('mousedown', outside, true);
    return () => window.removeEventListener('mousedown', outside, true);
  }, []);
  useLayoutEffect(() => placeCard(ref.current, target));

  const remove = () => {
    editor()?.chain().focus().unsetLink().run();
    linkTarget.value = null;
  };
  const save = () => {
    if (!url.trim()) return target.href ? remove() : close();
    const href = webAddress(url);
    if (!href) return setBad(true);
    const ed = editor();
    // The editor keeps its selection while the field has the focus.
    if (ed && !ed.state.selection.empty) {
      ed.chain()
        .focus()
        .setLink({ href })
        .setTextSelection(ed.state.selection.to)
        .command(({ tr }) => !!tr.removeStoredMark(ed.schema.marks.link)) // typing goes on after the link, not in it
        .run();
    }
    linkTarget.value = null;
  };

  return (
    <div class="ask-card link-card" ref={ref} role="dialog" aria-label="Link">
      <input
        class="ask-input"
        ref={focusOnMount}
        placeholder="Paste or type an address"
        aria-label="Address"
        aria-invalid={bad}
        spellcheck={false}
        dir="ltr"
        value={url}
        onInput={(e) => (setUrl(e.currentTarget.value), setBad(false))}
        onKeyDown={(e) => e.key === 'Enter' && (e.preventDefault(), save())}
      />
      {bad && <p class="status-error link-bad">That doesn't look like a web address.</p>}
      <div class="ask-actions">
        <button class="quiet-btn" data-strong onClick={save}>
          {target.href ? 'Save' : 'Add link'}
        </button>
        {target.href && (
          <>
            <button class="quiet-btn" onClick={() => openLink(target.href)}>
              Open
            </button>
            <button class="quiet-btn" onClick={remove}>
              Remove link
            </button>
          </>
        )}
      </div>
    </div>
  );
}
