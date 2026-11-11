import { computed, effect, signal } from '@preact/signals';
import { applyTypography } from '../lib/fonts';
import { Settings, type app, type settings } from '../lib/api';

export const config = signal<settings.Settings | null>(null);
export const providers = signal<app.ProviderInfo[]>([]);

export const chatProfile = computed(() => providers.value.find((p) => p.id === config.value?.chatProvider) ?? null);

export async function loadSettings() {
  const [c, p] = await Promise.all([Settings.Get(), Settings.Providers()]);
  config.value = c;
  providers.value = p;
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

// Typography follows settings live, including while previewing.
effect(() => {
  const c = config.value;
  if (c) applyTypography(c);
});
