// Font presets and the custom-font escape hatch. A "font" setting is a
// preset key, or any font family installed on the system.
export const fontPresets: { key: string; label: string; stack: string }[] = [
  { key: 'rounded', label: 'Rounded', stack: "'Nunito Variable', ui-rounded, system-ui, sans-serif" },
  { key: 'system', label: 'System', stack: "system-ui, 'Segoe UI Variable Text', 'Segoe UI', -apple-system, sans-serif" },
  { key: 'serif', label: 'Serif', stack: "'Iowan Old Style', Charter, 'Sitka Text', Cambria, Georgia, serif" },
  { key: 'mono', label: 'Mono', stack: "'Cascadia Code', 'JetBrains Mono', ui-monospace, Consolas, monospace" },
];

/** Monospace faces for code. All ship with Windows except JetBrains Mono (falls back). */
export const codeFontPresets: { key: string; label: string; stack: string }[] = [
  { key: 'cascadia', label: 'Cascadia', stack: "'Cascadia Code', 'Cascadia Mono', ui-monospace, Consolas, monospace" },
  { key: 'consolas', label: 'Consolas', stack: "Consolas, ui-monospace, monospace" },
  { key: 'jetbrains', label: 'JetBrains Mono', stack: "'JetBrains Mono', 'Cascadia Code', Consolas, monospace" },
  { key: 'courier', label: 'Courier', stack: "'Courier New', Courier, monospace" },
];

export function isPreset(font: string, presets = fontPresets): boolean {
  return presets.some((p) => p.key === font);
}

/** CSS font-family for a setting value; custom names fall back to the first preset. */
export function fontStack(font: string, presets = fontPresets): string {
  const preset = presets.find((p) => p.key === font);
  if (preset) return preset.stack;
  const safe = font.replace(/["\;{}]/g, '').trim();
  return safe ? `"${safe}", ${presets[0].stack}` : presets[0].stack;
}

/** Push typography settings into CSS variables. */
export function applyTypography(t: { noteFont: string; uiFont: string; codeFont: string; noteSize: number }) {
  const root = document.documentElement.style;
  root.setProperty('--mono', fontStack(t.codeFont, codeFontPresets));
  root.setProperty('--font-note', fontStack(t.noteFont));
  root.setProperty('--font-ui', fontStack(t.uiFont));
  root.setProperty('--note-size', `${t.noteSize}px`);
}
