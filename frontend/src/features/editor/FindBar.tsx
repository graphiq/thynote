import type { Editor } from '@tiptap/core';
import { useEffect, useRef } from 'preact/hooks';
import { onEscape } from '../../lib/keys';
import { Icon } from '../../ui/Icon';
import { closeFind, findUI, setFind, stepFind } from './find';

/** The find bar, pinned to the top of the note while you scroll. */
export function FindBar({ editor }: { editor: () => Editor | null }) {
  const ui = findUI.value;
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!ui.open) return;
    // preventScroll: focusing must not yank the page away from the match.
    input.current?.focus({ preventScroll: true });
    input.current?.select();
    return onEscape(() => {
      const ed = editor();
      if (ed) closeFind(ed);
    });
  }, [ui.open]);

  if (!ui.open) return null;
  const ed = editor();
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
          onInput={(e) => ed && setFind(ed, e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && ed) {
              e.preventDefault();
              stepFind(ed, e.shiftKey ? -1 : 1);
            }
          }}
        />
        <span class="find-count" aria-live="polite" data-none={!!ui.query && ui.count === 0}>
          {ui.query ? (ui.count ? `${ui.index + 1} of ${ui.count}` : 'No matches') : ''}
        </span>
        <button class="find-btn" title="Previous (Shift+Enter)" disabled={!ui.count} onClick={() => ed && stepFind(ed, -1)}>
          <Icon name="back" size={13} />
        </button>
        <button class="find-btn" title="Next (Enter)" disabled={!ui.count} onClick={() => ed && stepFind(ed, 1)}>
          <Icon name="caret" size={13} />
        </button>
        <button class="find-btn" title="Close (Esc)" onClick={() => ed && closeFind(ed)}>
          <Icon name="close" size={13} />
        </button>
      </div>
    </div>
  );
}
