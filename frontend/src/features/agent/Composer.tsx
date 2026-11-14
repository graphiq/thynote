// The assistant's input. "@" mentions a note: its full text goes with the
// message (so the assistant needn't search), shown as chips above the box
// so it's always clear what will be sent.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { searchNotes, type NoteHit } from '../../lib/noteSearch';
import { pretty } from '../../lib/format';
import { useSignalEffect } from '@preact/signals';
import { ask, cancel, composerDraft, running } from '../../state/agent';
import { chatProfile } from '../../state/settings';
import { titles } from '../../state/tree';
import { Icon } from '../../ui/Icon';
import { place } from '../../lib/zoom';
import { ASSISTANT } from '../../lib/assistant';
import { placeOf } from '../../lib/where';

const MAX_MENTIONS = 5; // the backend attaches at most this many
const LIMIT = 6;
// "@query" right before the caret: at the start or after whitespace.
const TRIGGER = /(?:^|\s)@([^@\n]{0,40})$/;

export function Composer() {
  const [text, setText] = useState('');
  const [mentions, setMentions] = useState<NoteHit[]>([]);
  const [query, setQuery] = useState<string | null>(null); // null: no list open
  const [hits, setHits] = useState<NoteHit[]>([]);
  const [active, setActive] = useState(0);
  const ref = useRef<HTMLTextAreaElement>(null);
  const busy = !!running.value;
  const p = chatProfile.value;

  useEffect(() => ref.current?.focus(), []);

  // Notes handed over from elsewhere (tree selection → "Ask about these").
  useSignalEffect(() => {
    const d = composerDraft.value;
    if (!d) return;
    composerDraft.value = null;
    setText((t) => d.text + t);
    setMentions((m) => [...m, ...d.notes.filter((n) => !m.some((x) => x.id === n.id)).map((n) => ({ ...n, folder: '' }))]);
    requestAnimationFrame(() => {
      const el = ref.current;
      if (el) {
        el.focus();
        el.setSelectionRange(el.value.length, el.value.length);
      }
    });
  });

  // Search as the query changes (debounced; stale answers dropped).
  useEffect(() => {
    if (query === null) return;
    let live = true;
    const t = window.setTimeout(async () => {
      const found = await searchNotes(query, LIMIT).catch(() => []);
      if (live) {
        setHits(found.filter((h) => !mentions.some((m) => m.id === h.id)));
        setActive(0);
      }
    }, 90);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [query]);

  const detect = (value: string, caret: number, picked = mentions) => {
    const m = value.slice(0, caret).match(TRIGGER);
    // "@Lab 3: pendulum …" (picked, typed or pasted) is a finished mention, not a new search.
    const done = mentionedIn(value, picked);
    const finished = m && done.some((p) => m[1].toLowerCase().startsWith((p.title || 'Untitled').toLowerCase()));
    setQuery(m && !finished && done.length < MAX_MENTIONS ? m[1] : null);
  };

  const pick = (hit: NoteHit) => {
    const el = ref.current!;
    const caret = el.selectionStart;
    const before = text.slice(0, caret).replace(/@[^@\n]{0,40}$/, `@${hit.title || 'Untitled'} `);
    const next = before + text.slice(caret);
    setText(next);
    setMentions((m) => (m.some((x) => x.id === hit.id) ? m : [...m, hit]));
    setQuery(null);
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(before.length, before.length);
    });
  };

  const send = () => {
    if (!text.trim() || busy) return;
    void ask(text, mentionedIn(text, mentions)); // only notes still mentioned are sent
    setText('');
    setMentions([]);
    setQuery(null);
  };

  const listOpen = query !== null && hits.length > 0;
  const shown = mentionedIn(text, mentions);

  return (
    <div class="composer">
      {shown.length > 0 && (
        <div class="composer-mentions" aria-label="Notes sent with this message">
          {shown.map((m) => (
            <span key={m.id} class="composer-mention">
              <Icon name="note" size={13} />
              <span>{m.title || 'Untitled'}</span>
              <button
                title="Don't send this note"
                onClick={() => {
                  setMentions((all) => all.filter((x) => x.id !== m.id));
                  setText((t) => t.replace(`@${m.title || 'Untitled'}`, m.title || 'Untitled'));
                }}
              >
                <Icon name="close" size={11} />
              </button>
            </span>
          ))}
        </div>
      )}
      <div class="composer-box">
        <textarea
          ref={ref}
          rows={1}
          placeholder={`Ask ${ASSISTANT} · @ to mention a note`}
          aria-label={`Ask ${ASSISTANT}`}
          dir="auto"
          value={text}
          onInput={(e) => {
            setText(e.currentTarget.value);
            detect(e.currentTarget.value, e.currentTarget.selectionStart);
          }}
          onClick={(e) => detect(e.currentTarget.value, e.currentTarget.selectionStart)}
          onKeyDown={(e) => {
            if (listOpen) {
              if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
                e.preventDefault();
                setActive((i) => (i + (e.key === 'ArrowDown' ? 1 : -1) + hits.length) % hits.length);
                return;
              }
              if (e.key === 'Enter' || e.key === 'Tab') {
                e.preventDefault();
                pick(hits[active]);
                return;
              }
              if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                setQuery(null);
                return;
              }
            }
            if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault();
              send();
            }
          }}
        />
        {busy ? (
          <button class="send" title="Stop" onClick={cancel}>
            <Icon name="stop" size={16} />
          </button>
        ) : (
          <button class="send" title="Send" disabled={!text.trim()} onClick={send}>
            <Icon name="arrowUp" size={16} />
          </button>
        )}
      </div>
      {listOpen && <MentionPicker anchor={ref.current!} hits={hits} active={active} onHover={setActive} onPick={pick} />}
      {p && (
        <p class="disclosure">
          {placeOf(p) === 'device'
            ? 'Everything stays on this device.'
            : placeOf(p) === 'server'
              ? 'Everything goes to your own Ollama server, and nowhere else.'
              : shown.length > 0
              ? `Your message and the ${shown.length === 1 ? 'note' : `${shown.length} notes`} you mentioned go to ${p.name}.`
              : `Your messages go to ${p.name}. Note content is shared only when you approve it or @mention it.`}
        </p>
      )}
    </div>
  );
}

/** The note list, above the input box. */
function MentionPicker(props: { anchor: HTMLElement; hits: NoteHit[]; active: number; onHover: (i: number) => void; onPick: (h: NoteHit) => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current!;
    const box = props.anchor.getBoundingClientRect();
    const { width, height } = el.getBoundingClientRect(); // screen pixels, like box
    place(el, Math.max(12, Math.min(box.left, window.innerWidth - width - 12)), box.top - height - 8);
  });
  return (
    <div class="mention-list" ref={ref} role="listbox">
      {props.hits.map((h, i) => (
        <button
          key={h.id}
          class="mention-item"
          role="option"
          aria-selected={i === props.active}
          onMouseEnter={() => props.onHover(i)}
          onMouseDown={(e) => {
            e.preventDefault(); // keep focus in the textarea
            props.onPick(h);
          }}
        >
          <Icon name="note" size={14} />
          <span class="mention-title">{h.title || 'Untitled'}</span>
          {h.folder && <span class="mention-folder">{pretty(h.folder)}</span>}
        </button>
      ))}
    </div>
  );
}

/**
 * The notes a message mentions: ones picked from the @ list, plus any
 * "@Exact title" typed or pasted. Longest titles match first ("@Lab 3:
 * pendulum" over "@Lab"); a title shared by two notes isn't guessed.
 */
function mentionedIn(text: string, picked: NoteHit[]): NoteHit[] {
  const out = picked.filter((m) => text.includes(`@${m.title || 'Untitled'}`));
  const map = titles.value;
  if (!map) return out.slice(0, MAX_MENTIONS);
  const byTitle = new Map<string, string[]>();
  for (const [id, t] of map) {
    if (t.trim().length < 2) continue;
    const k = t.trim().toLowerCase();
    byTitle.set(k, [...(byTitle.get(k) ?? []), id]);
  }
  let rest = text.toLowerCase();
  for (const k of [...byTitle.keys()].sort((a, b) => b.length - a.length)) {
    const tag = `@${k}`;
    const i = rest.indexOf(tag);
    if (i < 0) continue;
    const next = rest[i + tag.length];
    if (next && /[\p{L}\p{N}]/u.test(next)) continue; // "@Lab" inside "@Labs"
    rest = rest.slice(0, i) + ' '.repeat(tag.length) + rest.slice(i + tag.length); // consumed
    const ids = byTitle.get(k)!;
    if (ids.length === 1 && !out.some((o) => o.id === ids[0])) out.push({ id: ids[0], title: map.get(ids[0])!, folder: '' });
  }
  // In the order they appear in the message.
  const at = (n: NoteHit) => text.toLowerCase().indexOf(`@${(n.title || 'Untitled').toLowerCase()}`);
  return out.sort((a, b) => at(a) - at(b)).slice(0, MAX_MENTIONS);
}
