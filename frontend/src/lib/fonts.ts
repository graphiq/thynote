// Font presets and the custom-font escape hatch. A "font" setting is a
// preset key, or any font family installed on the system.
export const fontPresets: { key: string; label: string; stack: string }[] = [
  { key: 'rounded', label: 'Rounded', stack: "'Nunito Variable', ui-rounded, system-ui, sans-serif" },
  { key: 'system', label: 'System', stack: "system-ui, 'Segoe UI Variable Text', 'Segoe UI', -apple-system, sans-serif" },
  { key: 'serif', label: 'Serif', stack: "'Iowan Old Style', Charter, 'Sitka Text', Cambria, Georgia, serif" },
  { key: 'mono', label: 'Mono', stack: "'Cascadia Code', 'JetBrains Mono', ui-monospace, Consolas, monospace" },
];

export function isPreset(font: string): boolean {
  return fontPresets.some((p) => p.key === font);
}

/** CSS font-family for a setting value; custom names fall back to Rounded. */
export function fontStack(font: string): string {
  const preset = fontPresets.find((p) => p.key === font);
  if (preset) return preset.stack;
  const safe = font.replace(/["\;{}]/g, '').trim();
  return safe ? `"${safe}", ${fontPresets[0].stack}` : fontPresets[0].stack;
}

/** Push typography settings into CSS variables. */
export function applyTypography(t: { noteFont: string; uiFont: string; noteSize: number }) {
  const root = document.documentElement.style;
  root.setProperty('--font-note', fontStack(t.noteFont));
  root.setProperty('--font-ui', fontStack(t.uiFont));
  root.setProperty('--note-size', `${t.noteSize}px`);
}
