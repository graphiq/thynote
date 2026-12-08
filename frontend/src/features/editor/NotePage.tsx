import { useEffect, useRef } from 'preact/hooks';
import { current, restoring, setTitle, title } from '../../state/notes';
import { Icon } from '../../ui/Icon';
import { NoteIcon } from '../../ui/NoteIcon';
import { openIconPicker } from '../../ui/Pickers';
import { Editor, editorInstance, focusBody } from './Editor';
import { FindBar } from './FindBar';
import { Backlinks } from './Backlinks';
import { NoNote } from './NoNote';

export function NotePage() {
  const open = !!current.value;
  return (
    <>
    {!open && !restoring.value && <NoNote />}
    <div class="note-page" hidden={!open}>
      <FindBar editor={editorInstance} />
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
  const n = current.value;
  const pick = (e: MouseEvent) => {
    if (!n) return;
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    openIconPicker(n.id, n.icon, r.left, r.bottom + 6);
  };
  return (
    <div class="note-head" data-has-icon={!!n?.icon}>
      {n && !n.icon && (
        <button class="note-add-icon" title="Add icon" aria-label="Add icon" onClick={pick}>
          <Icon name="smiley" size={16} />
        </button>
      )}
      <div class="note-title-row">
        {n?.icon && (
          <button class="note-icon" title="Change icon" onClick={pick}>
            <NoteIcon name={n.icon} size="0.92em" />
          </button>
        )}
        <Title />
      </div>
    </div>
  );
}

function Title() {
  const ref = useRef<HTMLTextAreaElement>(null);
  const id = current.value?.id;
  useEffect(() => {
    // Fresh notes start in the title; existing ones leave focus alone.
    if (id && !title.peek()) ref.current?.focus();
  }, [id]);
  return (
    <textarea
      ref={ref}
      class="note-title"
      rows={1}
      placeholder="Untitled"
      aria-label="Note title"
      dir="auto"
      value={title.value}
      onInput={(e) => setTitle(e.currentTarget.value.replace(/\n/g, ''))}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === 'ArrowDown') {
          e.preventDefault();
          focusBody();
        }
      }}
    />
  );
}
