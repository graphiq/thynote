// Where a provider runs, in the words the UI uses everywhere: on this
// device, on the user's own server (a remote Ollama), or in a cloud.
import type { app } from './api';

export type Place = 'device' | 'server' | 'cloud';

export function placeOf(p: Pick<app.ProviderInfo, 'locality' | 'where'> | null | undefined): Place {
  if (!p || p.locality !== 'local') return p ? 'cloud' : 'device';
  return p.where && p.where !== 'this-computer' ? 'server' : 'device';
}

/** The local provider's place (smart features that always use Ollama). */
export function ollamaPlace(providers: app.ProviderInfo[]): Place {
  return placeOf(providers.find((p) => p.id === 'ollama'));
}
