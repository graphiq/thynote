import type { Editor } from '@tiptap/core';
import { useLayoutEffect, useRef } from 'preact/hooks';
import { onEscape } from '../../lib/keys';
import { Icon } from '../../ui/Icon';
import { closeFind, findUI, setFind, stepFind } from './find';

/** The find bar, pinned to the top of the note while you scroll. */
export function FindBar({ editor }: { editor: Editor }) {
  const ui = findUI(editor).value;
  const input = useRef<HTMLInputElement>(null);

  // Before the next key arrives, or it would land in the note.
  useLayoutEffect(() => {
    if (!ui.open) return;
    // preventScroll: focusing must not yank the page away from the match.
    input.current?.focus({ preventScroll: true });
    input.current?.select();
    return onEscape(() => closeFind(editor));
  }, [ui.open]);

  if (!ui.open) return null;
  return (
    <div class="find-dock">
      <div class="find-bar" role="search">
        <Icon name="search" size={14} />
        <input
          ref={input}
          class="find-input"
          placeholder="Find in note"
          aria-label="Find in note"
          dir="auto"
          value={ui.query}
          onInput={(e) => setFind(editor, e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              stepFind(editor, e.shiftKey ? -1 : 1);
            }
          }}
        />
        <span class="find-count" aria-live="polite" data-none={!!ui.query && ui.count === 0}>
          {ui.query ? (ui.count ? `${ui.index + 1} of ${ui.count}` : 'No matches') : ''}
        </span>
        <button class="find-btn" title="Previous (Shift+Enter)" disabled={!ui.count} onClick={() => stepFind(editor, -1)}>
          <Icon name="back" size={13} />
        </button>
        <button class="find-btn" title="Next (Enter)" disabled={!ui.count} onClick={() => stepFind(editor, 1)}>
          <Icon name="caret" size={13} />
        </button>
        <button class="find-btn" title="Close (Esc)" onClick={() => closeFind(editor)}>
          <Icon name="close" size={13} />
        </button>
      </div>
    </div>
  );
}
