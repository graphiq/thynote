// Themes. A theme is three choices: background, text and accent. Every other
// colour (surfaces, the quieter text levels, selection, scrims, folder tints)
// is derived from those, so a custom theme always stays coherent.
import { alpha, contrast, isHex, luminance, mix } from './color';

export type ThemeColors = { bg: string; text: string; accent: string };
export type ThemeDef = ThemeColors & { id: string; name: string; exact?: Record<string, string> };

export const PRESETS: ThemeDef[] = [
  {
    id: 'noir-rose', name: 'Noir rose', bg: '#0b090a', text: '#ece1e4', accent: '#d79aaa',
    // The original hand-tuned values, kept exactly.
    exact: {
      '--surface-1': '#110e0f', '--surface-2': '#171314', '--surface-3': '#1f1a1c', '--surface-hover': '#272123',
      '--text-2': '#ad9aa1', '--text-3': '#75636a', '--text-4': '#4b3e43', '--accent-ink': '#1a1013',
      '--hairline': 'rgb(238 214 222 / 0.05)',
    },
  },
  { id: 'graphite', name: 'Graphite', bg: '#0d0e10', text: '#e4e6ea', accent: '#a3b6d6' },
  { id: 'midnight', name: 'Midnight', bg: '#0a0d14', text: '#dfe5f2', accent: '#93a7e8' },
  { id: 'moss', name: 'Moss', bg: '#0b0d0b', text: '#e3e8e1', accent: '#9cc5a1' },
  { id: 'ember', name: 'Ember', bg: '#0e0a08', text: '#efe4dc', accent: '#e0a274' },
  { id: 'paper', name: 'Paper', bg: '#f6f2ef', text: '#2a2326', accent: '#a8506a' },
];

export const DEFAULT_THEME = PRESETS[0].id;

const FOLDER_TINTS: Record<string, string> = {
  slate: '#8ea8dc', sage: '#8fc29d', sand: '#d6b07a', lilac: '#b49ee3', teal: '#7fc3ba', clay: '#da977f',
};

export const isLight = (bg: string) => luminance(bg) > 0.4;

/** Every CSS token, from the three choices. */
export function tokens({ bg, text, accent }: ThemeColors): Record<string, string> {
  const light = isLight(bg);
  const tone = (t: number) => mix(mix(bg, text, t), accent, 0.08); // quieter text, faintly tinted
  const darkInk = mix('#000000', accent, 0.12);
  const t: Record<string, string> = {
    '--bg': bg,
    '--surface-1': mix(bg, text, light ? 0.03 : 0.025),
    '--surface-2': mix(bg, text, light ? 0.055 : 0.05),
    '--surface-3': mix(bg, text, light ? 0.09 : 0.085),
    '--surface-hover': mix(bg, text, 0.12),
    '--text': text,
    '--text-2': tone(0.72),
    '--text-3': tone(light ? 0.55 : 0.47),
    '--text-4': tone(light ? 0.34 : 0.28),
    '--accent': accent,
    '--accent-soft': alpha(accent, light ? 0.14 : 0.12),
    '--accent-ink': contrast(accent, '#ffffff') >= contrast(accent, darkInk) ? '#ffffff' : darkInk,
    '--hairline': alpha(text, light ? 0.08 : 0.05),
    '--selection': alpha(accent, light ? 0.26 : 0.22),
    '--scrim': alpha(mix(bg, '#000000', 0.3), light ? 0.3 : 0.5),
    '--danger': light ? '#b4424f' : '#e8a0a8',
  };
  // Folder tints are made for dark backgrounds; deepen them on light ones.
  for (const [k, v] of Object.entries(FOLDER_TINTS)) t[`--folder-${k}`] = light ? mix(v, text, 0.35) : v;
  return t;
}

/** The active theme's colours: a preset, a saved custom theme, or the default. */
export function resolveTheme(id: string, custom: ThemeDef[]): ThemeDef {
  const found = PRESETS.find((p) => p.id === id) ?? custom.find((c) => c.id === id);
  const ok = found && isHex(found.bg) && isHex(found.text) && isHex(found.accent);
  return ok ? found! : PRESETS[0];
}

export function applyTheme(theme: ThemeColors & { exact?: Record<string, string> }) {
  const root = document.documentElement;
  for (const [k, v] of Object.entries({ ...tokens(theme), ...theme.exact })) root.style.setProperty(k, v);
  root.style.colorScheme = isLight(theme.bg) ? 'light' : 'dark';
}
