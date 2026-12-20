// @mentions: type "@", pick a note, get a link chip. The chip stores the
// note's id and shows its *current* title (renames follow), opens the note
// on click, and reads as "@Title" to search and the assistant.
import { effect } from '@preact/signals';
import type { Editor } from '@tiptap/core';
import Mention from '@tiptap/extension-mention';
import type { SuggestionKeyDownProps, SuggestionProps } from '@tiptap/suggestion';
import { render } from 'preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Notes, message } from '../../lib/api';
import { searchNotes } from '../../lib/noteSearch';
import { pretty } from '../../lib/format';
import { toast } from '../../state/feedback';
import { current, followNote } from '../../state/notes';
import { titles } from '../../state/tree';
import { Icon } from '../../ui/Icon';
import { modLabel } from '../../lib/keys';
import { place } from '../../lib/zoom';

type Item = { id: string; title: string; folder: string } | { create: string };

const LIMIT = 7;

async function findNotes(query: string): Promise<Item[]> {
  const q = query.trim();
  const items: Item[] = await searchNotes(q, LIMIT, current.peek()?.id);
  const exact = items.some((i) => 'title' in i && i.title.toLowerCase() === q.toLowerCase());
  if (q && !exact) items.push({ create: q });
  return items;
}

export const NoteMention = Mention.extend({
  addNodeView() {
    return ({ node }) => {
      const dom = document.createElement('span');
      dom.className = 'note-mention';
      dom.contentEditable = 'false';
      const id = node.attrs.id as string;
      const label = (node.attrs.label as string) || 'Untitled';
      // Follow renames and deletions live.
      const stop = effect(() => {
        const map = titles.value;
        const title = map?.get(id);
        const missing = map !== null && title === undefined;
        dom.textContent = `@${title || label}`;
        dom.dataset.missing = String(missing);
        dom.title = missing ? 'This note was deleted' : `Open note (${modLabel}+click: beside this one)`;
      });
      dom.addEventListener('click', (e) => {
        e.preventDefault();
        if (dom.dataset.missing === 'true') toast('That note was deleted.');
        else followNote(e, id);
      });
      return { dom, destroy: stop, ignoreMutation: () => true };
    };
  },
}).configure({
  deleteTriggerWithBackspace: true,
  renderText: ({ node }) => `@${node.attrs.label ?? ''}`,
  suggestion: {
    char: '@',
    allowSpaces: true, // note titles have spaces: "@lab 3 pend…"
    items: ({ query }) => findNotes(query).catch(() => []),
    command: ({ editor, range, props }) => void insertMention(editor, range, props as Item),
    render: () => {
      let host: HTMLDivElement | null = null;
      let keyHandler: ((e: KeyboardEvent) => boolean) | null = null;
      const mount = (p: SuggestionProps<Item>) => {
        render(<MentionList props={p} onKeys={(h) => (keyHandler = h)} />, host!);
      };
      return {
        onStart: (p) => {
          host = document.createElement('div');
          document.body.appendChild(host);
          mount(p);
        },
        onUpdate: (p) => mount(p),
        onKeyDown: (p: SuggestionKeyDownProps) => (p.event.key === 'Escape' ? false : (keyHandler?.(p.event) ?? false)),
        onExit: () => {
          if (host) {
            render(null, host);
            host.remove();
          }
          host = null;
          keyHandler = null;
        },
      };
    },
  },
});

/** Insert the chip (creating the note first for "Create …"), then a space. */
async function insertMention(editor: Editor, range: { from: number; to: number }, item: Item) {
  let id: string, label: string;
  if ('create' in item) {
    try {
      const n = await Notes.CreateIn('');
      await Notes.Save(n.id, item.create, '');
      [id, label] = [n.id, item.create];
    } catch (e) {
      toast(message(e));
      return;
    }
  } else {
    [id, label] = [item.id, item.title || 'Untitled'];
  }
  editor
    .chain()
    .focus()
    .insertContentAt(range, [
      { type: 'mention', attrs: { id, label } },
      { type: 'text', text: ' ' },
    ])
    .run();
}

function MentionList({ props, onKeys }: { props: SuggestionProps<Item>; onKeys: (h: (e: KeyboardEvent) => boolean) => void }) {
  const [active, setActive] = useState(0);
  const ref = useRef<HTMLDivElement>(null);
  const items = props.items;
  useEffect(() => setActive(0), [props.query]);

  onKeys((e) => {
    if (!items.length) return false;
    if (e.key === 'ArrowDown') return setActive((i) => (i + 1) % items.length), true;
    if (e.key === 'ArrowUp') return setActive((i) => (i - 1 + items.length) % items.length), true;
    if (e.key === 'Enter' || e.key === 'Tab') return props.command(items[active] as never), true;
    return false;
  });

  // Fixed under the caret, flipped above near the bottom of the window.
  useLayoutEffect(() => {
    const el = ref.current;
    const at = props.clientRect?.();
    if (!el || !at) return;
    const { width, height } = el.getBoundingClientRect();
    place(el, Math.min(at.left, window.innerWidth - width - 12), at.bottom + 6 + height <= window.innerHeight - 12 ? at.bottom + 6 : at.top - height - 6);
  });

  return (
    <div class="mention-list" ref={ref} role="listbox">
      {items.length === 0 && <div class="mention-empty">{props.query ? 'No notes match' : 'No notes yet'}</div>}
      {items.map((it, i) => (
        <button
          key={'create' in it ? 'create' : it.id}
          class="mention-item"
          role="option"
          aria-selected={i === active}
          onMouseEnter={() => setActive(i)}
          onMouseDown={(e) => {
            e.preventDefault(); // keep the editor's selection
            props.command(it as never);
          }}
        >
          {'create' in it ? (
            <>
              <Icon name="plus" size={14} />
              <span class="mention-title">Create “{it.create}”</span>
            </>
          ) : (
            <>
              <Icon name="note" size={14} />
              <span class="mention-title">{it.title || 'Untitled'}</span>
              {it.folder && <span class="mention-folder">{pretty(it.folder)}</span>}
            </>
          )}
        </button>
      ))}
    </div>
  );
}
