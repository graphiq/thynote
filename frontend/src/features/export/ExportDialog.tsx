// Export the open note: as a PDF, a web page or Markdown, with the pages shown
// as they will come out.
import { signal } from '@preact/signals';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Data, message } from '../../lib/api';
import { useFocusTrap } from '../../lib/a11y';
import { onEscape } from '../../lib/keys';
import { toast } from '../../state/feedback';
import { current, flush, sealed } from '../../state/notes';
import { Choice } from '../../ui/Controls';
import { Icon } from '../../ui/Icon';
import { editorInstance } from '../editor/Editor';
import { closeFind, findUI } from '../editor/find';
import { PAGE, buildDocument, documentHTML, layOutPages, showPage, type Look, type Size } from './document';
import './export.css';

type Format = 'pdf' | 'html' | 'md';

export const exportOpen = signal(false);

// Kept while the app runs: the next note is usually wanted the same way.
const format = signal<Format>('pdf');
const look = signal<Look>('paper');
const size = signal<Size>(/^(en-(US|CA)|es-MX|fil)/.test(navigator.language) ? 'Letter' : 'A4');
const canPDF = signal<boolean | null>(null);

const about: Record<Format, string> = {
  pdf: 'To hand in, share or print.',
  html: 'One file that opens in any browser, pictures included.',
  md: 'Plain text for other apps, like Obsidian or GitHub. Pictures go in an “attachments” folder beside it.',
};

export function ExportDialog() {
  const note = current.value;
  // Its notes locking again closes it: the preview is the note's text.
  if (!exportOpen.value || !note || sealed.value) return null;
  return <Dialog key={note.id} id={note.id} title={note.title} locked={note.locked} />;
}

function Dialog({ id, title, locked }: { id: string; title: string; locked: boolean }) {
  const box = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLIFrameElement>(null);
  const [page, setPage] = useState<string | null>(null); // the document
  const [sheet, setSheet] = useState(0);
  const [sheets, setSheets] = useState(0); // 0 until laid out
  const [busy, setBusy] = useState(false);
  const f = format.value;
  const paged = f === 'pdf';
  const close = () => !busy && (exportOpen.value = false);
  useFocusTrap(box, true);
  useEffect(() => onEscape(close), [busy]);
  useEffect(() => box.current?.focus(), []);

  useEffect(() => {
    if (canPDF.peek() !== null) return;
    void Data.CanPDF().then((ok) => {
      canPDF.value = ok;
      if (!ok && format.peek() === 'pdf') format.value = 'html';
    });
  }, []);

  useEffect(() => {
    const editor = editorInstance();
    if (!editor) return;
    let live = true;
    if (findUI(editor).peek().open) closeFind(editor, false);
    editor.view.dom.blur(); // a formula being edited is drawn again
    setSheets(0);
    buildDocument(editor, title, look.value, size.value).then(
      (html) => live && setPage(html),
      (e) => live && toast(message(e)),
    );
    return () => void (live = false);
  }, [look.value, size.value]);

  const layOut = async () => {
    const doc = frame.current?.contentDocument;
    if (!doc?.querySelector('main')) return;
    await Promise.all([...doc.images].map((i) => i.decode().catch(() => {})));
    await doc.fonts.ready;
    if (frame.current?.contentDocument !== doc) return;
    const n = layOutPages(doc, size.peek());
    setSheets(n);
    setSheet((s) => Math.min(s, n - 1));
  };
  useLayoutEffect(() => {
    const doc = frame.current?.contentDocument;
    if (sheets && doc) showPage(doc, size.peek(), sheet);
  }, [sheet, sheets]);

  const save = async () => {
    const doc = frame.current?.contentDocument;
    if (f !== 'md' && (!sheets || !doc)) return;
    setBusy(true);
    try {
      await flush(); // Markdown is written from the saved note
      const path = await Data.ExportNote(id, f, f === 'md' ? '' : documentHTML(doc!));
      if (!path) return; // cancelled: the dialog stays
      exportOpen.value = false;
      toast(`Exported to ${path.split(/[\\/]/).pop()}`, {
        action: { label: 'Open', run: () => void Data.OpenExported(path).catch((e) => toast(message(e))) },
      });
    } catch (e) {
      toast(message(e));
    } finally {
      setBusy(false);
    }
  };

  const formats: { value: Format; label: string }[] = [
    { value: 'pdf', label: 'PDF' },
    { value: 'html', label: 'Web page' },
    { value: 'md', label: 'Markdown' },
  ];
  return (
    <div class="scrim scrim-fit" onMouseDown={(e) => e.target === e.currentTarget && close()}>
      <div ref={box} class="dialog export" role="dialog" aria-modal="true" aria-labelledby="export-title" tabIndex={-1}>
        <div class="export-preview" data-plain={f === 'md'}>
          <Sheet size={size.value}>
            {page && <iframe ref={frame} key={page} title="Preview" tabIndex={-1} sandbox="allow-same-origin" srcdoc={page} data-ready={sheets > 0} onLoad={() => void layOut()} />}
          </Sheet>
          {paged && (
            <div class="export-pager" aria-live="polite">
              <button class="icon-btn" aria-label="Previous page" disabled={sheet === 0} onClick={() => setSheet(sheet - 1)}>
                <Icon name="back" size={14} />
              </button>
              <span>{sheets ? `${sheet + 1} of ${sheets}` : '…'}</span>
              <button class="icon-btn" aria-label="Next page" disabled={sheet >= sheets - 1} onClick={() => setSheet(sheet + 1)}>
                <Icon name="caret" size={14} />
              </button>
            </div>
          )}
        </div>
        <div class="export-side">
          <h3 id="export-title">Export note</h3>
          <Choice value={f} options={canPDF.value === false ? formats.slice(1) : formats} onChange={(v) => (format.value = v)} />
          <p>{about[f]}</p>
          {canPDF.value === false && f === 'html' && <p>For a PDF, open it in your browser and print it to one.</p>}
          {f !== 'md' && (
            <div class="export-option">
              <span>Colours</span>
              <Choice value={look.value} options={[{ value: 'paper', label: 'Paper' }, { value: 'app', label: 'My theme' }]} onChange={(v) => (look.value = v)} />
            </div>
          )}
          {paged && (
            <div class="export-option">
              <span>Page</span>
              <Choice value={size.value} options={[{ value: 'A4', label: 'A4' }, { value: 'Letter', label: 'Letter' }]} onChange={(v) => (size.value = v)} />
            </div>
          )}
          {locked && (
            <p class="export-warning">
              <Icon name="lock" size={15} />
              <span>This note is locked, but the exported file won’t be. Anyone who gets it can read it.</span>
            </p>
          )}
          <div class="dialog-actions">
            <button class="quiet-btn" disabled={busy} onClick={close}>
              Cancel
            </button>
            <button class="quiet-btn" data-accent aria-busy={busy} disabled={busy || (f !== 'md' && !sheets)} onClick={() => void save()}>
              {busy ? 'Exporting…' : 'Export'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

/** One sheet of paper, as large as its space allows. */
function Sheet({ size, children }: { size: Size; children: preact.ComponentChildren }) {
  const space = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(0.4);
  const { width, height } = PAGE[size];
  useLayoutEffect(() => {
    const el = space.current!;
    const fit = () => setScale(Math.min(el.clientWidth / width, el.clientHeight / height));
    fit();
    const watch = new ResizeObserver(fit);
    watch.observe(el);
    return () => watch.disconnect();
  }, [size]);
  return (
    <div class="export-space" ref={space}>
      <div class="export-sheet" style={{ width: `${width * scale}px`, height: `${height * scale}px` }}>
        <div style={{ width: `${width}px`, height: `${height}px`, transform: `scale(${scale})`, transformOrigin: '0 0' }}>{children}</div>
      </div>
    </div>
  );
}
