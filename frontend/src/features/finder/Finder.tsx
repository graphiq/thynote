import { useFocusTrap } from '../../lib/a11y';
import { focusOnMount } from '../../lib/focus';
import { Fragment } from 'preact';
import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { Notes, Search, type search } from '../../lib/api';
import { isMac, modLabel, onEscape } from '../../lib/keys';
import { cleanSnippet, pretty } from '../../lib/format';
import { ago } from '../../lib/time';
import { ask } from '../../state/agent';
import { toggleSidebar } from '../../state/tree';
import { insertMedia } from '../editor/Editor';
import { pendingFind, revealQuery } from '../editor/find';
import { newNote, openBeside, openNote } from '../../state/notes';
import { showing } from '../../state/split';
import { agentOpen, finderOpen, go } from '../../state/ui';
import { Highlight } from '../../ui/Highlight';
import { Icon, type IconName } from '../../ui/Icon';
import './finder.css';
import { ASSISTANT } from '../../lib/assistant';

type Item =
  | { kind: 'note'; id: string; hit: search.Hit }
  | { kind: 'command'; id: string; icon: IconName; label: string; hint?: string; run: () => void };

const SEARCH_DELAY = 90;

function commands(query: string): Item[] {
  const all: Item[] = [
    { kind: 'command', id: 'new', icon: 'plus', label: 'New note', hint: `${modLabel} N`, run: () => void newNote() },
    { kind: 'command', id: 'media', icon: 'paperclip', label: 'Add image, video or file…', run: () => (go('note'), insertMedia()) },
    { kind: 'command', id: 'tree', icon: 'sidebar', label: 'Show or hide notes & folders', hint: `${modLabel} \\`, run: toggleSidebar },
    { kind: 'command', id: 'tasks', icon: 'tasks', label: 'Tasks', run: () => go('tasks') },
    { kind: 'command', id: 'schedule', icon: 'calendar', label: 'Schedule & calendars', run: () => go('schedule') },
    { kind: 'command', id: 'insights', icon: 'chart', label: 'Usage & performance', run: () => go('insights') },
    { kind: 'command', id: 'models', icon: 'cpu', label: 'Local models', run: () => go('models') },
    { kind: 'command', id: 'settings', icon: 'gear', label: 'Settings', hint: `${modLabel} ,`, run: () => go('settings') },
  ];
  const q = query.trim().toLowerCase();
  const matched = q ? all.filter((c) => c.kind === 'command' && c.label.toLowerCase().includes(q)) : all;
  if (q.length > 2) {
    matched.push({
      kind: 'command',
      id: 'ask',
      icon: 'assistant',
      label: `Ask ${ASSISTANT}: ${query.trim()}`,
      run: () => {
        agentOpen.value = true;
        void ask(query);
      },
    });
  }
  return matched;
}

export function Finder() {
  const [query, setQuery] = useState('');
  // Results remember which query produced them, so Enter never acts on
  // a stale list while a search is still in flight.
  const [results, setResults] = useState<{ q: string; hits: search.Hit[] }>({ q: '', hits: [] });
  const [active, setActive] = useState(0);
  const seq = useRef(0);
  const enterQueued = useRef(false);
  const list = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  useFocusTrap(box, true);

  const close = () => (finderOpen.value = false);
  useEffect(() => onEscape(close), []);
  // Load the embedding model while the user is still typing.
  useEffect(() => void Search.Warm().catch(() => {}), []);

  // Empty query shows recent notes; otherwise debounced hybrid search.
  // Responses that arrive out of order are dropped.
  useEffect(() => {
    const mine = ++seq.current;
    const q = query.trim();
    const t = window.setTimeout(
      async () => {
        const res = q
          ? await Search.Search(q, 12)
          : (await Notes.Recent(8)).map(
              (n) => ({ noteId: n.id, title: n.title, folder: n.folder, snippet: n.snippet, updatedAt: n.updatedAt }) as search.Hit,
            );
        if (mine === seq.current) {
          setResults({ q, hits: res ?? [] });
          setActive(0);
        }
      },
      q ? SEARCH_DELAY : 0,
    );
    return () => clearTimeout(t);
  }, [query]);

  const hits = results.hits;
  const fresh = results.q === query.trim();
  const items = useMemo<Item[]>(
    () => [...hits.map((h) => ({ kind: 'note' as const, id: h.noteId, hit: h })), ...commands(query)],
    [hits, query],
  );

  // Enter pressed before results arrived: act once they're in.
  useEffect(() => {
    if (fresh && enterQueued.current) {
      enterQueued.current = false;
      choose(items[0]);
    }
  }, [fresh, items]);

  useEffect(() => {
    list.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [active]);

  const choose = (item: Item | undefined, beside = false) => {
    if (!item) return;
    close();
    if (item.kind === 'note') {
      // A word match opens at the match; a meaning-only match just opens the note.
      const q = item.hit.byWords ? results.q : '';
      const ed = showing(item.id)?.editor.peek();
      if (q && ed) requestAnimationFrame(() => revealQuery(ed, q)); // already open: no reload will pick up a pending search
      else if (q) pendingFind.value = q;
      void (beside ? openBeside(item.id) : openNote(item.id));
    } else item.run();
  };

  const onKey = (e: KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActive((a) => Math.min(items.length - 1, a + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActive((a) => Math.max(0, a - 1));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (fresh) choose(items[active], isMac ? e.metaKey : e.ctrlKey);
      else enterQueued.current = true;
    }
  };

  const firstCommand = items.findIndex((i) => i.kind === 'command');

  return (
    <div class="finder-scrim" onMouseDown={close}>
      <div class="finder" ref={box} role="dialog" aria-modal="true" aria-label="Find" onMouseDown={(e) => e.stopPropagation()}>
        <div class="finder-input">
          <Icon name="search" />
          <input
            ref={focusOnMount}
            role="combobox"
            aria-expanded="true"
            aria-controls="finder-list"
            aria-autocomplete="list"
            aria-activedescendant={items[active] ? `finder-opt-${active}` : undefined}
            aria-label="Search notes, or type a command"
            dir="auto"
            placeholder="Search notes, or type a command"
            value={query}
            onInput={(e) => setQuery(e.currentTarget.value)}
            onKeyDown={onKey}
          />
        </div>
        <div class="finder-list" ref={list} id="finder-list" role="listbox" aria-label="Results">
          {hits.length > 0 && <div class="finder-section label" role="presentation">{query.trim() ? 'Notes' : 'Recent'}</div>}
          {query.trim() && hits.length === 0 && <div class="finder-empty" role="status">Nothing in your notes about “{query.trim()}”. I looked everywhere.</div>}
          {items.map((item, i) => (
            <Fragment key={item.kind + item.id}>
              {i === firstCommand && (
                <div class="finder-section label" role="presentation">
                  Go to
                </div>
              )}
              <button
                id={`finder-opt-${i}`}
                role="option"
                aria-selected={i === active}
                tabIndex={-1}
                class="finder-item"
                data-active={i === active}
                onMouseMove={() => i !== active && setActive(i)}
                onClick={(e) => choose(item, isMac ? e.metaKey : e.ctrlKey)}
              >
                {item.kind === 'note' ? <NoteRow hit={item.hit} /> : <CommandRow item={item} />}
              </button>
            </Fragment>
          ))}
        </div>
      </div>
    </div>
  );
}

function NoteRow({ hit }: { hit: search.Hit }) {
  return (
    <>
      <span class="finder-icon" aria-hidden="true">
        <Icon name="note" />
      </span>
      <span class="finder-main">
        <span class="finder-title">
          {hit.title || 'Untitled'}
          {hit.byMeaning && !hit.byWords && (
            <span class="finder-tag" title="Matched by meaning, not exact words">
              related
            </span>
          )}
        </span>
        {hit.snippet && (
          <span class="finder-snippet">
            <Highlight text={cleanSnippet(hit.snippet)} />
          </span>
        )}
      </span>
      <span class="finder-aside">{hit.folder ? pretty(hit.folder) : ago(hit.updatedAt)}</span>
    </>
  );
}

function CommandRow({ item }: { item: Extract<Item, { kind: 'command' }> }) {
  return (
    <>
      <span class="finder-icon" aria-hidden="true">
        <Icon name={item.icon} />
      </span>
      <span class="finder-main">
        <span class="finder-title">{item.label}</span>
      </span>
      {item.hint && <span class="kbd">{item.hint}</span>}
    </>
  );
}
