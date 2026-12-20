import { useEffect, useLayoutEffect, useRef } from 'preact/hooks';
import { restoring } from '../../state/notes';
import { focused } from '../../state/split';
import { Icon } from '../../ui/Icon';
import { NoteIcon } from '../../ui/NoteIcon';
import { openIconPicker } from '../../ui/Pickers';
import { Editor, focusBody } from './Editor';
import { FindBar } from './FindBar';
import { Backlinks } from './Backlinks';
import { NoNote } from './NoNote';
import { usePane } from './pane';
import { LockScreen } from '../vault/LockScreen';

const SAVE_DELAY_MS = 200;

function readScroll(key: string): number {
  try {
    return Number(localStorage.getItem(key)) || 0;
  } catch {
    return 0; // Storage unavailable: start at the top.
  }
}

function writeScroll(key: string, top: number) {
  try {
    if (top) localStorage.setItem(key, String(top));
    else localStorage.removeItem(key);
  } catch {
    /* Storage unavailable. */
  }
}

/** Remember each note's reading position independently of the editor selection. */
function useReadingPosition(id?: string) {
  const ref = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    if (!id) return;

    const page = ref.current!;
    const key = `thynote.scroll.${id}`;
    let top = 0;
    let timer = 0;

    const save = () => {
      if (!timer) return;
      clearTimeout(timer);
      timer = 0;
      writeScroll(key, top);
    };

    const onScroll = () => {
      if (!page.clientHeight || page.scrollTop === top) return;
      top = page.scrollTop; // By cleanup the next note may already be shorter.
      clearTimeout(timer);
      timer = window.setTimeout(save, SAVE_DELAY_MS);
    };

    // After the document swap, before the finder scrolls to its match.
    const frame = requestAnimationFrame(() => {
      top = readScroll(key);
      page.scrollTop = top;
      page.addEventListener('scroll', onScroll);
    });
    window.addEventListener('pagehide', save);

    return () => {
      cancelAnimationFrame(frame);
      page.removeEventListener('scroll', onScroll);
      window.removeEventListener('pagehide', save);
      save();
    };
  }, [id]);

  return ref;
}

export function NotePage() {
  const pane = usePane();
  const id = pane.note.value?.id;
  const locked = pane.sealed.value;
  const editor = pane.editor.value;
  const pageRef = useReadingPosition(locked ? undefined : id);

  return (
    <>
      {!id && !restoring.value && <NoNote />}
      {locked && <LockScreen key={id} />}
      <div ref={pageRef} class="note-page" hidden={!id || locked}>
        {editor && <FindBar editor={editor} />}
        <article class="note-column">
          <NoteHead />
          <Editor />
          <Backlinks />
        </article>
      </div>
    </>
  );
}

/**
 * Icon and title. With an icon it sits on the title's first line (sized in
 * em, so it scales with the note font); without one, "Add icon" appears
 * above on hover, so the title never shifts.
 */
function NoteHead() {
  const note = usePane().note.value;
  const icon = note?.icon;

  const pickIcon = (e: MouseEvent) => {
    if (!note) return;
    const { left, bottom } = (e.currentTarget as HTMLElement).getBoundingClientRect();
    openIconPicker(note.id, note.icon, left, bottom + 6);
  };

  return (
    <div class="note-head" data-has-icon={!!icon}>
      {note && !icon && (
        <button class="note-add-icon" title="Add icon" aria-label="Add icon" onClick={pickIcon}>
          <Icon name="smiley" size={16} />
        </button>
      )}
      <div class="note-title-row">
        {icon && (
          <button class="note-icon" title="Change icon" onClick={pickIcon}>
            <NoteIcon name={icon} size="0.92em" />
          </button>
        )}
        <Title />
      </div>
    </div>
  );
}

function Title() {
  const ref = useRef<HTMLTextAreaElement>(null);
  const pane = usePane();
  const id = pane.note.value?.id;

  useEffect(() => {
    // Fresh notes start in the title; existing ones leave focus alone.
    if (id && !pane.title.peek() && focused.peek() === pane) ref.current?.focus();
  }, [id]);

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'Enter' && e.key !== 'ArrowDown') return;
    e.preventDefault();
    focusBody(pane.editor.peek());
  };

  return (
    <textarea
      ref={ref}
      class="note-title"
      rows={1}
      placeholder="Untitled"
      aria-label="Note title"
      dir="auto"
      value={pane.title.value}
      onInput={(e) => pane.setTitle(e.currentTarget.value.replace(/\n/g, ''))}
      onKeyDown={onKeyDown}
    />
  );
}
