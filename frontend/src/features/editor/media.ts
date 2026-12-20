// Media in notes: images, video, audio, and any other file as a card.
// Files are stored by the backend (internal/media) and referenced by URL.
// Drop or paste to add; drag the right edge of an image or video to resize.
import { Node, type Editor } from '@tiptap/core';
import { Plugin } from '@tiptap/pm/state';
import type { Node as PMNode } from '@tiptap/pm/model';
import { MediaFiles, message, type media } from '../../lib/api';
import { bytes } from '../../lib/format';
import { confirm, toast } from '../../state/feedback';

type Attrs = { src: string; kind: 'image' | 'video' | 'audio' | 'file'; name: string; size: number; width: number | null };

const dataAttr = (name: string, parse: (v: string) => unknown = (v) => v) => ({
  default: null as unknown,
  parseHTML: (el: HTMLElement) => {
    const v = el.getAttribute(`data-${name}`);
    return v == null ? null : parse(v);
  },
  renderHTML: (attrs: Record<string, unknown>) => (attrs[name] == null ? {} : { [`data-${name}`]: String(attrs[name]) }),
});

export const Media = Node.create<{ note: () => string }>({
  name: 'media',
  addOptions: () => ({ note: () => '' }), // the id of the note being edited
  group: 'block',
  atom: true,
  draggable: true,

  addAttributes() {
    return {
      src: dataAttr('src'),
      kind: dataAttr('kind'),
      name: dataAttr('name'),
      size: dataAttr('size', Number),
      width: dataAttr('width', Number), // % of the column; null = natural size
    };
  },
  parseHTML: () => [{ tag: 'figure[data-src]' }],
  renderHTML: ({ HTMLAttributes }) => ['figure', HTMLAttributes],

  addNodeView() {
    return ({ node, getPos, editor }) => mediaView(node, getPos as () => number, editor);
  },

  addProseMirrorPlugins() {
    const editor = this.editor;
    return [
      new Plugin({
        props: {
          handleDrop: (view, event, _slice, moved) => {
            const files = [...(event.dataTransfer?.files ?? [])];
            if (moved || !files.length) return false;
            event.preventDefault();
            const at = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos ?? view.state.selection.to;
            void addFiles(editor, files, at);
            return true;
          },
          handlePaste: (view, event) => {
            const files = [...(event.clipboardData?.files ?? [])];
            if (!files.length) return false;
            void addFiles(editor, files, view.state.selection.from);
            return true;
          },
        },
      }),
    ];
  },
});

/** Store files and insert them at a position, in order. */
async function addFiles(editor: Editor, files: File[], at: number) {
  const big = files.reduce((s, f) => s + f.size, 0) > 20 * 1024 * 1024;
  if (big) toast(files.length === 1 ? `Adding ${files[0].name}…` : `Adding ${files.length} files…`);
  const saved: media.Saved[] = [];
  const noteIn = noteOf(editor);
  const note = noteIn();
  for (const f of files) {
    try {
      saved.push(await upload(f, note));
    } catch (e) {
      toast(`Couldn't add ${f.name}: ${message(e)}`);
    }
  }
  if (noteIn() === note) insert(editor, saved, at);
  else if (saved.length) toast("You opened another note before the file was ready, so it wasn't added. Add it again.");
}

/** Which note an editor has open: its pane's, whichever pane you're in. */
const noteOf = (editor: Editor): (() => string) => editor.extensionManager.extensions.find((x) => x.name === 'media')!.options.note;

/** Insert from the system file picker, at the cursor. */
export async function pickMedia(editor: Editor) {
  try {
    const note = noteOf(editor);
    const id = note();
    const saved = await MediaFiles.Pick(id);
    if (saved?.length && note() === id) insert(editor, saved, editor.state.selection.from);
  } catch (e) {
    toast(message(e));
  }
}

function insert(editor: Editor, saved: media.Saved[], at: number) {
  if (!saved.length) return;
  const nodes = saved.map((s) => ({ type: 'media', attrs: { src: s.src, kind: s.kind, name: s.name, size: s.size, width: null } }));
  editor.chain().focus().insertContentAt(Math.min(at, editor.state.doc.content.size), nodes).run();
}

/** The note it's for decides how it's stored: a locked note's files are encrypted. */
async function upload(file: File, note: string): Promise<media.Saved> {
  const res = await fetch(`/media?note=${encodeURIComponent(note)}`, {
    method: 'POST',
    headers: { 'X-Filename': encodeURIComponent(file.name || 'pasted') },
    body: file,
  });
  if (!res.ok) throw new Error((await res.text()) || res.statusText);
  return (await res.json()) as media.Saved;
}

// Node view ---------------------------------------------------------------

function mediaView(initial: PMNode, getPos: () => number, editor: Editor) {
  let node = initial;
  const dom = document.createElement('figure');
  dom.className = 'media';
  let body: HTMLElement | null = null;

  const render = () => {
    const a = node.attrs as Attrs;
    dom.dataset.kind = a.kind;
    dom.style.width = a.width && a.kind !== 'file' && a.kind !== 'audio' ? `${a.width}%` : '';
    if (body?.dataset.src === a.src) return;
    dom.replaceChildren();
    body = element(a);
    body.dataset.src = a.src;
    dom.append(body);
    if (a.kind === 'image' || a.kind === 'video') dom.append(handle());
  };

  // Drag the right edge; width is saved as a share of the column so it
  // survives window and font-size changes.
  const handle = () => {
    const h = document.createElement('span');
    h.className = 'media-handle';
    h.title = 'Drag to resize';
    h.addEventListener('pointerdown', (e) => {
      e.preventDefault();
      e.stopPropagation();
      h.setPointerCapture(e.pointerId);
      const column = editor.view.dom.getBoundingClientRect().width;
      const start = dom.getBoundingClientRect().width;
      const x0 = e.clientX;
      let pct = (start / column) * 100;
      dom.classList.add('is-resizing');
      const move = (ev: PointerEvent) => {
        pct = Math.max(15, Math.min(100, ((start + ev.clientX - x0) / column) * 100));
        dom.style.width = `${pct}%`;
      };
      const up = () => {
        h.removeEventListener('pointermove', move);
        dom.classList.remove('is-resizing');
        const pos = getPos();
        if (typeof pos === 'number') {
          editor.view.dispatch(editor.state.tr.setNodeMarkup(pos, undefined, { ...node.attrs, width: Math.round(pct) }));
        }
      };
      h.addEventListener('pointermove', move);
      h.addEventListener('pointerup', up, { once: true });
    });
    return h;
  };

  render();
  return {
    dom,
    update(n: PMNode) {
      if (n.type !== node.type) return false;
      node = n;
      render();
      return true;
    },
    selectNode: () => dom.classList.add('is-selected'),
    deselectNode: () => dom.classList.remove('is-selected'),
    // Let video/audio controls and the resize handle work without the editor stealing the events.
    stopEvent: (e: Event) => {
      const t = e.target as HTMLElement;
      return !!t.closest('.media-handle, video, audio, .media-file');
    },
    ignoreMutation: () => true,
  };
}

async function openFile(src: string) {
  const encrypted = src.startsWith('/sealed/');
  const ok =
    !encrypted ||
    (await confirm(
      'Open it in another app?',
      'Open',
      'That app needs a readable copy. thynote deletes the copy when your notes lock again, but the app may keep one of its own.',
    ));
  if (ok) await MediaFiles.Open(src).catch((e) => toast(message(e)));
}

function element(a: Attrs): HTMLElement {
  switch (a.kind) {
    case 'image': {
      const img = document.createElement('img');
      img.src = a.src;
      img.alt = a.name ?? '';
      img.draggable = false;
      img.loading = 'lazy';
      return img;
    }
    case 'video':
    case 'audio': {
      const el = document.createElement(a.kind);
      el.src = a.src;
      el.controls = true;
      el.preload = 'metadata';
      return el;
    }
    default: {
      const b = document.createElement('button');
      b.className = 'media-file';
      b.type = 'button';
      b.title = 'Open with the default app';
      const name = document.createElement('span');
      name.className = 'media-file-name';
      name.textContent = a.name || 'File';
      const size = document.createElement('span');
      size.className = 'media-file-size';
      size.textContent = a.size ? bytes(a.size) : '';
      const ext = document.createElement('span');
      ext.className = 'media-file-ext';
      ext.textContent = (a.name?.includes('.') ? a.name.split('.').pop()! : 'file').slice(0, 4);
      b.append(ext, name, size);
      b.addEventListener('click', () => void openFile(a.src));
      return b;
    }
  }
}
