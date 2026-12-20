import { arrowNav } from '../../lib/a11y';
import type { Signal } from '@preact/signals';
import type { Editor } from '@tiptap/core';
import { useLayoutEffect, useRef } from 'preact/hooks';
import { Icon, type IconName } from '../../ui/Icon';
import type { AskTarget } from './AskCard';
import { linkOn, selectLink, type LinkTarget } from './LinkCard';
import { usePane } from './pane';
import { place } from '../../lib/zoom';
import { config } from '../../state/settings';

/** Selection position in viewport coordinates. */
export type BubbleState = { x: number; top: number; bottom: number };

type Mark = { icon: IconName; title: string; active: string; run: (e: Editor) => void };

const marks: Mark[] = [
  { icon: 'bold', title: 'Bold (Ctrl B)', active: 'bold', run: (e) => e.chain().focus().toggleBold().run() },
  { icon: 'italic', title: 'Italic (Ctrl I)', active: 'italic', run: (e) => e.chain().focus().toggleItalic().run() },
  { icon: 'strike', title: 'Strikethrough', active: 'strike', run: (e) => e.chain().focus().toggleStrike().run() },
  { icon: 'code', title: 'Code', active: 'code', run: (e) => e.chain().focus().toggleCode().run() },
  { icon: 'heading', title: 'Heading', active: 'heading', run: (e) => e.chain().focus().toggleHeading({ level: 2 }).run() },
  { icon: 'superscript', title: 'Superscript (or type x^2 then space)', active: 'superscript', run: (e) => e.chain().focus().toggleSuperscript().run() },
  { icon: 'checkSquare', title: 'Checklist', active: 'taskItem', run: (e) => e.chain().focus().toggleTaskList().run() },
];

const GAP = 8;
const EDGE = 12;

/**
 * Formatting appears only when text is selected. It's centred over the
 * selection but always kept inside the writing area (never under the file
 * tree or off the window), and flips below the text when there's no room above.
 * Settings › Appearance can turn it off.
 */
type Props = {
  state: Signal<BubbleState | null>;
  onAsk: (about: AskTarget) => void;
  onLink: (link: LinkTarget) => void;
};

export function Bubble({ state, onAsk, onLink }: Props) {
  const pane = usePane();
  const ref = useRef<HTMLDivElement>(null);
  const pos = state.value;
  const ed = pane.editor.value;

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || !pos) return;
    const area = (el.closest('.stage') ?? document.body).getBoundingClientRect();
    const { width, height } = el.getBoundingClientRect();
    const left = Math.max(area.left + EDGE, Math.min(pos.x - width / 2, area.right - width - EDGE));
    const above = pos.top - height - GAP;
    place(el, left, above >= area.top + EDGE ? above : pos.bottom + GAP);
    el.style.visibility = 'visible';
  });

  if (!pos || !ed || config.value?.formatBar === false) return null;
  return (
    <div class="bubble" ref={ref} role="toolbar" aria-label="Formatting" onKeyDown={(e) => arrowNav(e, e.currentTarget, '.bubble-btn', 'horizontal')} onMouseDown={(e) => e.preventDefault() /* keep the selection */}>
      {marks.map((m) => (
        <button key={m.title} title={m.title} class="bubble-btn" aria-pressed={ed.isActive(m.active)} onClick={() => m.run(ed)}>
          <Icon name={m.icon} size={16} />
        </button>
      ))}
      <button title="Link" class="bubble-btn" aria-pressed={!!linkOn(ed)} onClick={() => onLink(selectLink(ed, pos))}>
        <Icon name="link" size={16} />
      </button>
      {/* Asking sends the passage to a model and logs it: never from a locked note. */}
      {!pane.note.value?.locked && (
        <>
          <span class="bubble-sep" role="separator" />
          <button class="bubble-btn bubble-ask" title="Ask about this selection" onClick={() => {
            const about = askAbout(ed, pos);
            if (about) onAsk(about);
          }}>
            <Icon name="assistant" size={16} />
            Ask
          </button>
        </>
      )}
    </div>
  );
}

/** What the ask card is about: the current selection; answers can go just after its block. */
function askAbout(ed: Editor, pos: BubbleState): AskTarget | null {
  const { from, to, $to } = ed.state.selection;
  const text = ed.state.doc.textBetween(from, to, '\n').trim();
  if (!text) return null;
  return {
    id: Date.now(),
    text,
    insertAt: $to.depth >= 1 ? $to.after(1) : to,
    x: pos.x,
    top: pos.top,
    bottom: pos.bottom,
  };
}
