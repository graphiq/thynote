import { useEffect, useRef } from 'preact/hooks';
import { signal, useSignalEffect } from '@preact/signals';
import { Editor as TipTap, type JSONContent } from '@tiptap/core';
import { EditorState } from '@tiptap/pm/state';
import StarterKit from '@tiptap/starter-kit';
import { Placeholder } from '@tiptap/extensions';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { attachBody, current, markDirty, reloads } from '../../state/notes';
import { config } from '../../state/settings';
import { AskCard, askTarget } from './AskCard';
import { Bubble, type BubbleState } from './Bubble';
import { CodeBlock } from './codeblock';
import { Direction } from './direction';
import { MathPreview } from './math';
import { Media, pickMedia } from './media';
import { Subscript, Superscript } from './scripts';
import { NoteMention } from './mentions';
import { Find, closeFind, findUI, pendingFind, revealQuery, setFind } from './find';
import './editor.css';

const bubble = signal<BubbleState | null>(null);
let instance: TipTap | null = null;

/** Lets the title field hand focus to the body. */
export function focusBody(atStart = true) {
  if (!instance) return;
  // Focus now: TipTap's focus command waits a frame, and keys typed in that
  // frame would still land in the title.
  instance.view.focus();
  instance.commands.focus(atStart ? 'start' : 'end');
}

/** The live editor (for the find bar, which lives outside it). */
export const editorInstance = () => instance;

/** Ctrl+F: open the find bar, starting from the selected text if any. */
export function openFind() {
  if (!instance) return;
  const { from, to, empty } = instance.state.selection;
  const picked = empty ? '' : instance.state.doc.textBetween(from, to, ' ').trim().slice(0, 100);
  findUI.value = { ...findUI.peek(), open: true };
  setFind(instance, picked || findUI.peek().query);
}

/** Add images, video, audio or files from the system picker at the cursor. */
export function insertMedia() {
  if (instance) void pickMedia(instance);
}

function parse(body: string): JSONContent | string {
  if (!body) return '';
  try {
    return JSON.parse(body) as JSONContent;
  } catch {
    return body;
  }
}

/**
 * The editor is mounted once and never re-rendered by Preact. Switching
 * notes swaps the document and resets history, so undo can't leak across
 * notes.
 */
export function Editor() {
  const host = useRef<HTMLDivElement>(null);
  const loadedId = useRef<string | null>(null);

  useEffect(() => {
    const editor = new TipTap({
      element: host.current!,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          link: { openOnClick: false, autolink: true },
          codeBlock: false, // replaced by the highlighted one
          code: { HTMLAttributes: { spellcheck: 'false' } }, // inline `code`
        }),
        CodeBlock,
        Direction,
        TaskList,
        TaskItem.configure({ nested: true }),
        Placeholder.configure({ placeholder: 'Blank page. Your move.' }),
        Media,
        Superscript,
        Subscript,
        NoteMention,
        Find,
        MathPreview,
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
      },
      onUpdate: () => markDirty(),
      // Transactions (not just selection changes) so toggled marks show at once.
      onTransaction: ({ editor }) => {
        const sel = editor.state.selection;
        const { from, to, empty } = sel;
        // No text formatting for an empty selection or a selected block like an image.
        if (empty || !editor.isFocused || 'node' in sel) {
          if (bubble.peek()) bubble.value = null;
          return;
        }
        // Viewport coordinates; the bubble clamps itself to the writing area.
        const a = editor.view.coordsAtPos(from);
        const b = editor.view.coordsAtPos(to);
        bubble.value = { x: (a.left + b.right) / 2, top: Math.min(a.top, b.top), bottom: Math.max(a.bottom, b.bottom) };
      },
      onBlur: () => {
        bubble.value = null;
      },
    });
    instance = editor;
    attachBody(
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
    return () => {
      attachBody(null);
      instance = null;
      editor.destroy();
    };
  }, []);

  // Spellcheck setting, applied live.
  useSignalEffect(() => {
    const on = config.value?.spellcheck ?? true;
    instance?.view.dom.setAttribute('spellcheck', String(on));
  });

  useSignalEffect(() => {
    const note = current.value;
    const editor = instance;
    if (!note) {
      loadedId.current = null;
      return;
    }
    const load = `${note.id} ${reloads.value}`;
    if (!editor || loadedId.current === load) return;
    loadedId.current = load;
    editor.commands.setContent(parse(note.body), { emitUpdate: false });
    const { doc, plugins } = editor.state;
    editor.view.updateState(EditorState.create({ doc, plugins }));
    bubble.value = null;
    askTarget.value = null; // a different note: the old selection is gone
    // Opened from Ctrl+K on a word match: show where it matched.
    const q = pendingFind.peek();
    pendingFind.value = null;
    if (q) requestAnimationFrame(() => revealQuery(editor, q));
    else if (findUI.peek().open) closeFind(editor, false);
  });

  return (
    <div class="editor-host" ref={host}>
      <Bubble state={bubble} editor={() => instance} />
      <AskCard editor={() => instance} />
    </div>
  );
}
