import { useState } from 'preact/hooks';
import { codeFontPresets, fontPresets, fontStack, isPreset } from '../../lib/fonts';
import { config, previewSettings, saveSettings, zoomBy } from '../../state/settings';
import { ZOOM_STEPS } from '../../lib/zoom';
import { Choice, Stepper, Toggle } from '../../ui/Controls';
import { Themes } from './Themes';

export function Appearance() {
  const c = config.value!;
  return (
    <>
      <Themes />
      <FontPicker label="Note font" hint="Used for titles and the page you write on." field="noteFont" value={c.noteFont} />
      <FontPicker label="Interface font" hint="Menus, lists and the assistant." field="uiFont" value={c.uiFont} />
      <FontPicker
        label="Code font"
        hint="Code blocks and inline code."
        field="codeFont"
        value={c.codeFont}
        presets={codeFontPresets}
      />
      <div class="setting">
        <div class="setting-text">
          <span>Note text size</span>
        </div>
        <Stepper value={c.noteSize} min={12} max={24} unit="px" onChange={(v) => void saveSettings({ noteSize: v })} />
      </div>
      <div class="setting">
        <div class="setting-text">
          <span>Zoom</span>
          <span class="muted">Ctrl + and Ctrl −, or Ctrl and scroll. Ctrl 0 resets.</span>
        </div>
        <span class="stepper">
          <button onClick={() => zoomBy(-1)} disabled={c.zoom <= ZOOM_STEPS[0]} aria-label="Zoom out">
            −
          </button>
          <span class="stepper-value">
            {Math.round((c.zoom || 1) * 100)}
            <span class="muted"> %</span>
          </span>
          <button onClick={() => zoomBy(1)} disabled={c.zoom >= ZOOM_STEPS[ZOOM_STEPS.length - 1]} aria-label="Zoom in">
            +
          </button>
        </span>
      </div>
      <div class="setting">
        <div class="setting-text">
          <span>Scrollbars</span>
          <span class="muted">A thin bar at the right edge of long pages, to see where you are and drag through them.</span>
        </div>
        <Choice
          value={c.scrollbars || 'scrolling'}
          options={[
            { value: 'hidden', label: 'Hidden' },
            { value: 'scrolling', label: 'While scrolling' },
            { value: 'always', label: 'Always' },
          ]}
          onChange={(v) => void saveSettings({ scrollbars: v })}
        />
      </div>
      <div class="setting">
        <div class="setting-text">
          <span>Spellcheck</span>
          <span class="muted">Underline misspelled words while you write. Code is never checked.</span>
        </div>
        <Toggle label="Spellcheck" on={c.spellcheck} onChange={(v) => void saveSettings({ spellcheck: v })} />
      </div>
      <div class="setting">
        <div class="setting-text">
          <span>Toolbar on selected text</span>
          <span class="muted">Bold, headings, checklists, links and Ask. When it's off, shortcuts like Ctrl B still work, but Ask and the link button are hidden.</span>
        </div>
        <Toggle label="Toolbar on selected text" on={c.formatBar} onChange={(v) => void saveSettings({ formatBar: v })} />
      </div>
    </>
  );
}

/** Presets render in their own face; "Custom" takes any installed font family. */
function FontPicker({
  label,
  hint,
  field,
  value,
  presets = fontPresets,
}: {
  label: string;
  hint: string;
  field: 'noteFont' | 'uiFont' | 'codeFont';
  value: string;
  presets?: typeof fontPresets;
}) {
  const custom = !isPreset(value, presets);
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
        {presets.map((p) => (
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
            style={{ fontFamily: draft ? fontStack(draft, presets) : undefined }}
            onInput={(e) => {
              setDraft(e.currentTarget.value);
              if (e.currentTarget.value.trim()) previewSettings({ [field]: e.currentTarget.value.trim() });
            }}
            onBlur={commit}
            onKeyDown={(e) => e.key === 'Enter' && commit()}
          />
          <span class="muted key-help">The font must be installed on this computer. If it isn't, {presets[0].label} is used.</span>
        </div>
      )}
    </div>
  );
}
