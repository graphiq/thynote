import { computed, effect, signal } from '@preact/signals';
import { applyTypography } from '../lib/fonts';
import { applyTheme, isLight, resolveTheme } from '../lib/theme';
import { hexToRgb } from '../lib/color';
import { WindowSetBackgroundColour, WindowSetDarkTheme, WindowSetLightTheme } from '../../wailsjs/runtime/runtime';
import { applyZoom, stepZoom } from '../lib/zoom';
import { setScrollbarMode, type ScrollbarMode } from '../ui/scrollbars';
import { dismiss, toast } from './feedback';
import { Settings, type app, type settings } from '../lib/api';

export const config = signal<settings.Settings | null>(null);
export const providers = signal<app.ProviderInfo[]>([]);

export const chatProfile = computed(() => providers.value.find((p) => p.id === config.value?.chatProvider) ?? null);

export async function loadSettings() {
  const [c, p] = await Promise.all([Settings.Get(), Settings.Providers()]);
  config.value = c;
  providers.value = p;
}

let zoomToast = 0;

/** Ctrl + / Ctrl − (dir 1 / -1), or Ctrl 0 to reset (dir 0). */
export function zoomBy(dir: 1 | -1 | 0) {
  const c = config.peek();
  if (!c) return;
  const zoom = dir === 0 ? 1 : stepZoom(c.zoom || 1, dir);
  if (zoom === c.zoom) return;
  void saveSettings({ zoom });
  dismiss(zoomToast); // one toast that updates, not a stack
  zoomToast = toast(`Zoom ${Math.round(zoom * 100)}%${zoom === 1 ? '' : ' · Ctrl+0 to reset'}`);
}

export async function saveSettings(patch: Partial<settings.Settings>) {
  const next = { ...config.peek(), ...patch } as settings.Settings;
  config.value = next; // optimistic
  config.value = await Settings.Save(next);
}

/** Apply a change locally without saving (live previews while typing). */
export function previewSettings(patch: Partial<settings.Settings>) {
  config.value = { ...config.peek(), ...patch } as settings.Settings;
}

export async function refreshProviders() {
  providers.value = await Settings.Providers();
}

// Typography and theme follow settings live, including while previewing.
effect(() => {
  const c = config.value;
  if (!c) return;
  applyTypography(c);
  applyZoom(c.zoom || 1);
  setScrollbarMode((c.scrollbars || 'scrolling') as ScrollbarMode);
  const theme = resolveTheme(c.theme, c.themes ?? []);
  applyTheme(theme);
  try {
    // The window behind the page and its title bar match the theme too.
    const [r, g, b] = hexToRgb(theme.bg);
    WindowSetBackgroundColour(r, g, b, 255);
    if (isLight(theme.bg)) WindowSetLightTheme();
    else WindowSetDarkTheme();
  } catch {
    /* plain browser during development */
  }
});
