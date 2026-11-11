import { useEffect, useRef } from 'preact/hooks';
import { current, setTitle, title } from '../../state/notes';
import { Editor, focusBody } from './Editor';

export function NotePage() {
  return (
    <div class="note-page">
      <article class="note-column">
        <Title />
        <Editor />
      </article>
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
