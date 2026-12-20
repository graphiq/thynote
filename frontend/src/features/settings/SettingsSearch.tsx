// Search in settings. It reads the panels themselves, which are all on the
// page with only one shown, so every setting is found without being listed
// anywhere, by its name, its explanation or its choices.
import { signal } from '@preact/signals';
import { useEffect, useRef } from 'preact/hooks';
import { arrowNav } from '../../lib/a11y';
import { modLabel, onEscape } from '../../lib/keys';
import { settingsTab, type SettingsTab } from '../../state/ui';
import { Icon } from '../../ui/Icon';

export const settingsQuery = signal('');

/** What people may call things that settings don't say themselves. */
const ALSO: Record<SettingsTab, string> = {
  assistant: 'ai chat model provider api key cloud privacy',
  local: 'ollama gpu ram offline ai',
  smart: 'ai embedding index tags tasks',
  appearance: 'dark mode light mode colour color look font size theme',
  sync: 'computer device pair usb transfer',
  locked: 'encrypt encryption password lock private secret security',
  data: 'backup export import restore save markdown',
  general: 'date format privacy telemetry',
};

type Found = { tab: SettingsTab; label: string; title: string; hint: string; row: HTMLElement | null; rank: number };

const squash = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();

function search(query: string, tabs: { id: SettingsTab; label: string }[]): Found[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const has = (text: string) => words.every((w) => text.toLowerCase().includes(w));
  const out: Found[] = [];
  for (const { id, label } of tabs) {
    if (has(`${label} ${ALSO[id]}`)) out.push({ tab: id, label, title: label, hint: 'All of these settings', row: null, rank: has(label) ? 0 : 2 });
    for (const row of document.querySelectorAll<HTMLElement>(`#settings-panel-${id} :is(.setting, .provider)`)) {
      const title = squash(row.querySelector('.setting-text > :first-child, .provider-name')?.textContent);
      if (!title || !has(`${label} ${row.textContent}`)) continue;
      const hint = squash(row.querySelector('.setting-text > .muted, .provider-summary')?.textContent);
      out.push({ tab: id, label, title, hint, row, rank: has(title) ? 1 : has(`${title} ${hint}`) ? 3 : 4 });
    }
  }
  return out.sort((a, b) => a.rank - b.rank);
}

/** Show a setting where it lives, and point it out. */
function reveal({ tab, row }: Found) {
  settingsQuery.value = '';
  settingsTab.value = tab;
  requestAnimationFrame(() => {
    const at = row?.isConnected ? row : document.getElementById(`settings-tab-${tab}`);
    at?.scrollIntoView({ block: 'center' });
    // The row, not its control: an Enter held a little long would change it.
    if (row) row.tabIndex = -1;
    at?.focus({ preventScroll: true });
    if (!row) return;
    row.dataset.found = 'true';
    window.setTimeout(() => delete row.dataset.found, 1600);
  });
}

export function SettingsSearchField() {
  const q = settingsQuery.value;
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => () => void (settingsQuery.value = ''), []);
  // Escape empties the search first, and leaves settings next time.
  useEffect(
    () =>
      q
        ? onEscape(() => {
            settingsQuery.value = '';
            input.current?.focus();
          })
        : undefined,
    [!!q],
  );
  const results = () => document.querySelector<HTMLElement>('.settings-results');
  return (
    <label class="settings-search">
      <Icon name="search" size={14} />
      <input
        ref={input}
        type="text"
        placeholder="Search"
        title={`Search settings (${modLabel} F)`}
        aria-label="Search settings"
        spellcheck={false}
        value={q}
        onInput={(e) => (settingsQuery.value = e.currentTarget.value)}
        onKeyDown={(e) => {
          const list = results();
          if (!list) return;
          if (e.key === 'Enter') list.querySelector<HTMLElement>('button')?.click();
          else if (e.key === 'ArrowDown') arrowNav(e, list, 'button');
        }}
      />
    </label>
  );
}

export function SettingsResults({ tabs }: { tabs: { id: SettingsTab; label: string }[] }) {
  const q = settingsQuery.value.trim();
  if (!q) return null;
  const found = search(q, tabs);
  if (!found.length) return <p class="muted settings-none">Nothing in settings matches “{q}”.</p>;
  return (
    <div class="settings-results" role="group" aria-label="Matching settings" onKeyDown={(e) => arrowNav(e, e.currentTarget, 'button')}>
      {found.map((f, i) => (
        <button key={`${f.tab} ${f.title} ${i}`} onClick={() => reveal(f)}>
          <span class="settings-result-title">{f.title}</span>
          {f.row && <span class="settings-result-tab">{f.label}</span>}
          {f.hint && <span class="settings-result-hint">{f.hint}</span>}
        </button>
      ))}
    </div>
  );
}
