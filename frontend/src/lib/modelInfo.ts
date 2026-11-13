// What a model is good at, by name: how many languages it handles, whether
// it can use tools (which the assistant needs), and a longer description for
// a tooltip. Based on what each model's makers publish; guidance, not a
// guarantee. Unknown models get nothing.
export type ModelInfo = {
  multilingual: boolean;
  tools?: boolean;
  /** One or two sentences for the tooltip: strengths and language coverage. */
  detail: string;
};

const rules: { match: RegExp; info: ModelInfo }[] = [
  { match: /embed/i, info: { multilingual: false, tools: false, detail: 'Builds the search index. It is not a chat model.' } },
  {
    match: /allam/i,
    info: { multilingual: true, tools: false, detail: 'Arabic specialist that also speaks English. Good for Arabic chat and writing, but it cannot search or change notes.' },
  },
  {
    match: /qwen/i,
    info: { multilingual: true, tools: true, detail: 'Strong all-rounder in many languages, including Arabic and Chinese. qwen3:8b passed 33 of 33 assistant tests (thinking off).' },
  },
  {
    match: /gemma/i,
    info: { multilingual: true, tools: false, detail: 'Handles many languages, including Arabic. Good for writing and summaries, but it cannot search or change notes.' },
  },
  {
    match: /gemini/i,
    info: { multilingual: true, tools: true, detail: 'Handles many languages, including Arabic. Fast and reliable with tools; the best answers overall.' },
  },
  {
    match: /gpt-oss/i,
    info: { multilingual: false, tools: true, detail: 'Best in English. Strong reasoning and reliable tool use (gpt-oss-20b passed 24 of 33 assistant tests before the latest fixes).' },
  },
  // Meta lists 8 languages for Llama 3.1–3.3: en, de, fr, it, pt, hi, es, th.
  {
    match: /llama-?3/i,
    info: { multilingual: true, tools: true, detail: '8 languages: English, German, French, Italian, Portuguese, Hindi, Spanish and Thai (no Arabic). llama3.2 passed 22 of 33 assistant tests: fine for chat, unreliable at doing things.' },
  },
  {
    match: /mistral|mixtral/i,
    info: { multilingual: true, tools: true, detail: 'Mainly English and European languages. Uses tools.' },
  },
];

export function modelInfo(model: string): ModelInfo | null {
  return rules.find((r) => r.match.test(model))?.info ?? null;
}

/** Short tags for a chip: "multilingual", "no tools". Details go in the tooltip. */
export function modelTags(model: string): string[] {
  const i = modelInfo(model);
  if (!i || /embed/i.test(model)) return [];
  const tags: string[] = [];
  if (i.multilingual) tags.push('multilingual');
  if (i.tools === false) tags.push('no tools');
  return tags;
}
