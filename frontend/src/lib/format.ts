/** "School/Data Structures" → "School / Data Structures". */
export const pretty = (path: string) => path.split('/').join(' / ');

/**
 * Note text for previews: drops the list, heading and checkbox markers that
 * plain text keeps ("# Idea", "- eggs", "[x] Q1"), which read as raw markup.
 */
export function cleanSnippet(s: string): string {
  return s
    .replace(/\s*\n+\s*/g, ' · ') // keep line breaks visible in one-line previews
    .replace(/(^|\s)(#{1,3}|[-•]|\[[ x]\])(?=\s)/g, '$1')
    .replace(/\s+/g, ' ')
    .trim();
}

const units = ['B', 'KB', 'MB', 'GB', 'TB'];

/** 1536 → "1.5 KB". */
export function bytes(n: number): string {
  if (!n) return '0 B';
  const i = Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  const v = n / 1024 ** i;
  return `${v >= 10 || i === 0 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

/** Milliseconds until a moment, as "4 min" / "40 s"; "" when past. */
export function until(ms: number, now = Date.now()): string {
  const d = ms - now;
  if (d <= 0) return '';
  if (d < 60_000) return `${Math.ceil(d / 1000)} s`;
  if (d < 3_600_000) return `${Math.ceil(d / 60_000)} min`;
  return `${Math.round(d / 3_600_000)} h`;
}
