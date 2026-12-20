import { useEffect, useRef } from 'preact/hooks';
import { effect, untracked, useSignal, useSignalEffect } from '@preact/signals';
import { Editor as TipTap, type JSONContent } from '@tiptap/core';
import { EditorState } from '@tiptap/pm/state';
import StarterKit from '@tiptap/starter-kit';
import { Placeholder } from '@tiptap/extensions';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { focused } from '../../state/split';
import { config } from '../../state/settings';
import { isMac, modLabel } from '../../lib/keys';
import { openLink, webAddress } from '../../lib/links';
import { AskCard, type AskTarget } from './AskCard';
import { Bubble, type BubbleState } from './Bubble';
import { CodeBlock } from './codeblock';
import { Direction } from './direction';
import { LinkCard, type LinkTarget } from './LinkCard';
import { MathPreview } from './math';
import { Media, pickMedia } from './media';
import { Subscript, Superscript } from './scripts';
import { Sums } from './sums';
import { NoteMention } from './mentions';
import { Find, closeFind, findUI, pendingFind, revealQuery, setFind } from './find';
import { usePane } from './pane';
import './editor.css';

/** Lets the title field hand focus to the body. */
export function focusBody(editor: TipTap | null) {
  if (!editor) return;
  // Focus now: TipTap's focus command waits a frame, and keys typed in that
  // frame would still land in the title.
  editor.view.focus();
  editor.commands.focus('start');
}

/** The editor of the pane you're in. */
export const editorInstance = () => focused.peek().editor.peek();

/** Ctrl+F: open the find bar, starting from the selected text if any. */
export function openFind() {
  const editor = editorInstance();
  if (!editor) return;
  const { from, to, empty } = editor.state.selection;
  const picked = empty ? '' : editor.state.doc.textBetween(from, to, ' ').trim().slice(0, 100);
  const ui = findUI(editor);
  ui.value = { ...ui.peek(), open: true };
  setFind(editor, picked || ui.peek().query);
}

/** Add images, video, audio or files from the system picker at the cursor. */
export function insertMedia() {
  const editor = editorInstance();
  if (editor) void pickMedia(editor);
}

function parse(body: string): JSONContent | string {
  if (!body) return '';
  try {
    return JSON.parse(body) as JSONContent;
  } catch {
    return body;
  }
}

/** The address of the link under the pointer, if any. */
const linkAt = (e: MouseEvent) => (e.target as Element).closest?.('.prose a[href]')?.getAttribute('href') ?? '';

/** Where the selection is, in viewport coordinates; the bubble clamps itself to the writing area. */
function around(editor: TipTap): BubbleState {
  const a = editor.view.coordsAtPos(editor.state.selection.from);
  const b = editor.view.coordsAtPos(editor.state.selection.to);
  return { x: (a.left + b.right) / 2, top: Math.min(a.top, b.top), bottom: Math.max(a.bottom, b.bottom) };
}

/**
 * A pane's editor is mounted once and never re-rendered by Preact. Switching
 * notes swaps the document and resets history, so undo can't leak across
 * notes.
 */
export function Editor() {
  const pane = usePane();
  const bubble = useSignal<BubbleState | null>(null);
  const asking = useSignal<AskTarget | null>(null);
  const linking = useSignal<LinkTarget | null>(null);
  const host = useRef<HTMLDivElement>(null);
  const found = useRef<string | null>(null);

  useEffect(() => {
    const editor = new TipTap({
      element: host.current!,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          link: {
            openOnClick: false, // a click edits; Ctrl+click opens (handleClick below)
            autolink: true,
            defaultProtocol: 'https',
            markdownLinks: true, // [text](https://…) as typed
            // Not any word in brackets: "f[x](y)" is maths or code, not a link.
            isAllowedUri: (url, { defaultValidate }) => defaultValidate(url) && (/^[a-z][\w+.-]*:/i.test(url) || !!webAddress(url)),
          },
          codeBlock: false, // replaced by the highlighted one
          code: { HTMLAttributes: { spellcheck: 'false' } }, // inline `code`
        }),
        CodeBlock,
        Direction,
        TaskList,
        TaskItem.configure({ nested: true }),
        Placeholder.configure({ placeholder: 'Blank page. Your move.' }),
        Media.configure({ note: () => pane.note.peek()?.id ?? '' }),
        Superscript,
        Subscript,
        NoteMention,
        Find,
        MathPreview,
        Sums,
      ],
      editorProps: {
        // A function, so the spellcheck setting applies live (re-read on each update).
        attributes: () => ({
          class: 'prose',
          spellcheck: String(config.peek()?.spellcheck ?? true),
          role: 'textbox',
          'aria-multiline': 'true',
          'aria-label': 'Note',
        }),
        handleClick: (_view, _pos, e) => {
          const href = linkAt(e);
          if (!href || !(isMac ? e.metaKey : e.ctrlKey)) return false;
          openLink(href);
          return true;
        },
      },
      onUpdate: () => pane.markDirty(),
      // Transactions (not just selection changes) so toggled marks show at once.
      onTransaction: ({ editor }) => {
        const sel = editor.state.selection;
        // No text formatting for an empty selection or a selected block like an image.
        if (sel.empty || !editor.isFocused || 'node' in sel) {
          if (bubble.peek()) bubble.value = null;
          return;
        }
        bubble.value = around(editor);
      },
      onBlur: () => {
        bubble.value = null;
      },
    });
    pane.editor.value = editor;
    // A pane opening or closing moves the text: the toolbar stays with it.
    const moved = new ResizeObserver(() => bubble.peek() && (bubble.value = around(editor)));
    moved.observe(host.current!);
    pane.attachBody(
      () => JSON.stringify(editor.getJSON()),
      // A newer version saved elsewhere: swap it in where the cursor was,
      // without an undo step (undo shouldn't revert someone else's change).
      (body) => {
        const at = editor.state.selection.from;
        editor.chain().setMeta('addToHistory', false).setContent(parse(body), { emitUpdate: false }).run();
        const pos = Math.min(at, editor.state.doc.content.size);
        try {
          editor.commands.setTextSelection(pos);
        } catch {
          /* position no longer valid; leave the default */
        }
      },
    );
    // The note's text goes in at the very moment the pane changes notes, not a
    // frame later: typing or a save in between would mix two notes up.
    let loaded = '';
    const stopLoading = effect(() => {
      const note = pane.note.value;
      const load = note ? `${note.id} ${pane.reloads.value}` : '';
      if (load === loaded) return;
      loaded = load;
      if (!note) return;
      untracked(() => {
        editor.commands.setContent(parse(note.body), { emitUpdate: false });
        const { doc, plugins } = editor.state;
        editor.view.updateState(EditorState.create({ doc, plugins }));
        bubble.value = null;
        asking.value = linking.value = null; // a different note: the old selection is gone
      });
    });
    return () => {
      stopLoading();
      moved.disconnect();
      const left = JSON.stringify(editor.getJSON());
      pane.attachBody(() => left); // a save that's still due writes what was last here
      pane.editor.value = null;
      editor.destroy();
    };
  }, []);

  // Spellcheck setting, applied live.
  useSignalEffect(() => {
    const on = config.value?.spellcheck ?? true;
    pane.editor.value?.view.dom.setAttribute('spellcheck', String(on));
  });

  // After that has painted. Opened from Ctrl+K on a word match: show where it matched.
  useSignalEffect(() => {
    const note = pane.note.value;
    const editor = pane.editor.value;
    const load = note ? `${note.id} ${pane.reloads.value}` : null;
    if (!editor || found.current === load) return;
    found.current = load;
    if (!note) return;
    const q = pendingFind.peek();
    pendingFind.value = null;
    if (q) requestAnimationFrame(() => revealQuery(editor, q));
    else if (findUI(editor).peek().open) closeFind(editor, false);
  });

  return (
    <div
      class="editor-host"
      ref={host}
      onMouseOver={(e) => {
        const href = linkAt(e);
        e.currentTarget.title = href ? `${href}\n${modLabel}+click to open` : '';
      }}
    >
      <Bubble state={bubble} onAsk={(t) => (asking.value = t)} onLink={(t) => (linking.value = t)} />
      <AskCard target={asking} />
      <LinkCard target={linking} />
    </div>
  );
}
