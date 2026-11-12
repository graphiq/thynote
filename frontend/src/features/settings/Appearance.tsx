import { useState } from 'preact/hooks';
import { fontPresets, fontStack, isPreset } from '../../lib/fonts';
import { config, previewSettings, saveSettings } from '../../state/settings';
import { Stepper, Toggle } from '../../ui/Controls';

export function Appearance() {
  const c = config.value!;
  return (
    <>
      <FontPicker label="Note font" hint="Used for titles and the page you write on." field="noteFont" value={c.noteFont} />
      <FontPicker label="Interface font" hint="Menus, lists and the assistant." field="uiFont" value={c.uiFont} />
      <div class="setting">
        <div class="setting-text">
          <span>Note text size</span>
        </div>
        <Stepper value={c.noteSize} min={12} max={24} unit="px" onChange={(v) => void saveSettings({ noteSize: v })} />
      </div>
      <div class="setting">
        <div class="setting-text">
          <span>Spellcheck</span>
          <span class="muted">Underline misspelled words while you write. Code is never checked.</span>
        </div>
        <Toggle label="Spellcheck" on={c.spellcheck} onChange={(v) => void saveSettings({ spellcheck: v })} />
      </div>
    </>
  );
}

/** Presets render in their own face; "Custom" takes any installed font family. */
function FontPicker({ label, hint, field, value }: { label: string; hint: string; field: 'noteFont' | 'uiFont'; value: string }) {
  const custom = !isPreset(value);
  const [editing, setEditing] = useState(custom);
  const [draft, setDraft] = useState(custom ? value : '');

  const commit = () => {
    const name = draft.trim();
    if (name) void saveSettings({ [field]: name });
  };

  return (
    <div class="setting setting-stack">
      <div class="setting-text">
        <span>{label}</span>
        <span class="muted">{hint}</span>
      </div>
      <div class="font-choices">
        {fontPresets.map((p) => (
          <button
            key={p.key}
            class="font-choice"
            style={{ fontFamily: p.stack }}
            aria-pressed={value === p.key}
            onClick={() => {
              setEditing(false);
              void saveSettings({ [field]: p.key });
            }}
          >
            {p.label}
          </button>
        ))}
        <button class="font-choice" aria-pressed={custom || editing} onClick={() => setEditing(true)}>
          Custom…
        </button>
      </div>
      {editing && (
        <div class="font-custom">
          <input
            class="field"
            placeholder="Any installed font, e.g. Inter, Iosevka, Literata"
            value={draft}
            style={{ fontFamily: draft ? fontStack(draft) : undefined }}
            onInput={(e) => {
              setDraft(e.currentTarget.value);
              if (e.currentTarget.value.trim()) previewSettings({ [field]: e.currentTarget.value.trim() });
            }}
            onBlur={commit}
            onKeyDown={(e) => e.key === 'Enter' && commit()}
          />
          <span class="muted key-help">The font must be installed on this computer. If it isn't, Rounded is used.</span>
        </div>
      )}
    </div>
  );
}
