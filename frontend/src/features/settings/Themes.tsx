// Theme choice and the theme maker. A custom theme is three colours; the rest
// of the palette is derived (lib/theme.ts). Edits preview live and save
// shortly after you stop changing them.
import { useRef, useState } from 'preact/hooks';
import { arrowNav } from '../../lib/a11y';
import { contrast } from '../../lib/color';
import { PRESETS, resolveTheme, type ThemeDef } from '../../lib/theme';
import { confirm } from '../../state/feedback';
import { config, previewSettings, saveSettings } from '../../state/settings';
import { ColorPicker } from '../../ui/ColorPicker';
import { Icon } from '../../ui/Icon';

type Field = 'bg' | 'text' | 'accent';

const FIELDS: { key: Field; label: string; suggestions: string[] }[] = [
  { key: 'bg', label: 'Background', suggestions: ['#0b090a', '#0d0e10', '#0a0d14', '#0b0d0b', '#0e0a08', '#141018', '#f6f2ef', '#fbfbfa'] },
  { key: 'text', label: 'Text', suggestions: ['#ece1e4', '#e4e6ea', '#dfe5f2', '#e3e8e1', '#efe4dc', '#ffffff', '#2a2326', '#1d2024'] },
  { key: 'accent', label: 'Accent', suggestions: ['#d79aaa', '#a3b6d6', '#93a7e8', '#9cc5a1', '#e0a274', '#b49ee3', '#7fc3ba', '#a8506a'] },
];

export function Themes() {
  const c = config.value!;
  const custom = (c.themes ?? []) as ThemeDef[];
  const active = resolveTheme(c.theme, custom);
  const activeCustom = custom.find((t) => t.id === active.id) ?? null;
  const [editing, setEditing] = useState(false);
  const [picker, setPicker] = useState<{ field: Field; x: number; y: number } | null>(null);
  const saveTimer = useRef(0);

  // Preview at once; save once the changes settle.
  const update = (id: string, patch: Partial<ThemeDef>) => {
    // Read the latest (not this render's) so quick drags don't drop changes.
    const themes = ((config.peek()!.themes ?? []) as ThemeDef[]).map((t) => (t.id === id ? { ...t, ...patch } : t));
    previewSettings({ themes });
    clearTimeout(saveTimer.current);
    saveTimer.current = window.setTimeout(() => void saveSettings({ themes: config.peek()!.themes }), 350);
  };

  const create = () => {
    const n = custom.length + 1;
    const t: ThemeDef = { id: `my-${Date.now().toString(36)}`, name: `My theme ${n}`, bg: active.bg, text: active.text, accent: active.accent };
    void saveSettings({ themes: [...custom, t], theme: t.id });
    setEditing(true);
  };

  const remove = async (t: ThemeDef) => {
    if (!(await confirm(`Delete “${t.name}”?`, 'Delete', 'You can make it again any time.'))) return;
    void saveSettings({ themes: custom.filter((x) => x.id !== t.id), theme: c.theme === t.id ? PRESETS[0].id : c.theme });
    setEditing(false);
  };

  const all = [...PRESETS, ...custom];
  return (
    <div class="setting setting-stack">
      <div class="setting-text">
        <span>Theme</span>
        <span class="muted">Pick one, or make your own from three colours.</span>
      </div>
      <div class="theme-choices" role="radiogroup" aria-label="Theme" onKeyDown={(e) => arrowNav(e, e.currentTarget, '.theme-choice', 'horizontal')}>
        {all.map((t) => (
          <button
            key={t.id}
            class="theme-choice"
            role="radio"
            aria-checked={t.id === active.id}
            onClick={() => {
              if (t.id !== active.id) setEditing(false);
              void saveSettings({ theme: t.id });
            }}
          >
            <ThemeSwatch t={t} />
            {t.name}
          </button>
        ))}
        <button class="theme-choice" onClick={create} title="New theme, starting from the current one">
          <Icon name="plus" size={14} />
          New theme
        </button>
      </div>

      {activeCustom && !editing && (
        <button class="quiet-btn theme-edit-btn" onClick={() => setEditing(true)}>
          <Icon name="pencil" size={14} />
          Edit “{activeCustom.name}”
        </button>
      )}

      {activeCustom && editing && (
        <div class="theme-editor">
          <input
            class="field theme-name"
            aria-label="Theme name"
            value={activeCustom.name}
            dir="auto"
            onInput={(e) => update(activeCustom.id, { name: e.currentTarget.value })}
          />
          {FIELDS.map((f) => (
            <div key={f.key} class="theme-color-row">
              <span>{f.label}</span>
              <button
                class="theme-color-btn"
                aria-label={`${f.label}: ${activeCustom[f.key]}. Change`}
                onClick={(e) => {
                  const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
                  setPicker({ field: f.key, x: r.left, y: r.bottom + 6 });
                }}
              >
                <span class="theme-color-dot" style={{ background: activeCustom[f.key] }} />
                <span class="theme-color-hex">{activeCustom[f.key]}</span>
              </button>
            </div>
          ))}
          <Readability t={activeCustom} />
          <div class="theme-editor-actions">
            <button class="quiet-btn" data-strong onClick={() => setEditing(false)}>
              Done
            </button>
            <button class="quiet-btn" onClick={() => void remove(activeCustom)}>
              <Icon name="trash" size={14} />
              Delete theme
            </button>
          </div>
        </div>
      )}

      {picker && activeCustom && (
        <ColorPicker
          label={FIELDS.find((f) => f.key === picker.field)!.label}
          value={activeCustom[picker.field]}
          at={picker}
          suggestions={FIELDS.find((f) => f.key === picker.field)!.suggestions}
          onChange={(hex) => update(activeCustom.id, { [picker.field]: hex })}
          onClose={() => setPicker(null)}
        />
      )}
    </div>
  );
}

/** A tiny preview: the background with a text line and an accent dot. */
function ThemeSwatch({ t }: { t: ThemeDef }) {
  return (
    <span class="theme-swatch" style={{ background: t.bg }} aria-hidden="true">
      <span class="theme-swatch-line" style={{ background: t.text }} />
      <span class="theme-swatch-dot" style={{ background: t.accent }} />
    </span>
  );
}

/** Warn (gently) when a choice would be hard to read. */
function Readability({ t }: { t: ThemeDef }) {
  const text = contrast(t.text, t.bg);
  const accent = contrast(t.accent, t.bg);
  const notes: string[] = [];
  if (text < 4.5) notes.push('Text is close to the background, so it may be hard to read.');
  if (accent < 2.2) notes.push('The accent barely stands out from the background.');
  if (!notes.length) return null;
  return (
    <p class="note-line theme-warning" role="status">
      {notes.join(' ')}
    </p>
  );
}
