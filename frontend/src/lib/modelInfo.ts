// What a model is good at, by name: languages (from what each model's makers
// publish) and whether it can use tools (which the assistant needs).
// Guidance, not a guarantee; unknown models get no tags.
export type ModelInfo = { languages: string; arabic: boolean; tools?: boolean };

const rules: { match: RegExp; info: ModelInfo }[] = [
  { match: /embed/i, info: { languages: 'Search index only', arabic: false, tools: false } },
  { match: /allam/i, info: { languages: 'Arabic specialist · English', arabic: true, tools: false } },
  { match: /qwen/i, info: { languages: 'Multilingual, incl. Arabic', arabic: true, tools: true } },
  { match: /gemma/i, info: { languages: 'Multilingual, incl. Arabic', arabic: true, tools: false } },
  { match: /gemini/i, info: { languages: 'Multilingual, incl. Arabic', arabic: true, tools: true } },
  { match: /gpt-oss/i, info: { languages: 'Best in English', arabic: false, tools: true } },
  // Meta lists 8 languages for Llama 3.1–3.3: en, de, fr, it, pt, hi, es, th.
  { match: /llama-?3/i, info: { languages: '8 languages · no Arabic', arabic: false, tools: true } },
  { match: /mistral|mixtral/i, info: { languages: 'Multilingual (European)', arabic: false, tools: true } },
];

export function modelInfo(model: string): ModelInfo | null {
  return rules.find((r) => r.match.test(model))?.info ?? null;
}

/** Short tags for a chip: "Arabic · tools". */
export function modelTags(model: string): string[] {
  const i = modelInfo(model);
  if (!i) return [];
  const tags: string[] = [];
  if (i.arabic) tags.push('Arabic');
  if (i.tools === false) tags.push('no tools');
  return tags;
}
