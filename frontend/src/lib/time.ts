const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
const dayFmt = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
const timeFmt = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' });

const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

/** "just now", "5 min ago", "yesterday", "12 Mar". */
export function ago(ms: number, now = Date.now()): string {
  const d = now - ms;
  if (d < MIN) return 'just now';
  if (d < HOUR) return rtf.format(-Math.round(d / MIN), 'minute');
  if (d < DAY) return rtf.format(-Math.round(d / HOUR), 'hour');
  if (d < 7 * DAY) return rtf.format(-Math.round(d / DAY), 'day');
  return dayFmt.format(ms);
}

function startOfDay(ms: number): number {
  const d = new Date(ms);
  d.setHours(0, 0, 0, 0);
  return d.getTime();
}

/** Due label: "Today 15:00", "Tomorrow", "Fri 14 Nov", "2 days late". */
export function due(ms: number, hasTime: boolean, now = Date.now()): string {
  const days = Math.round((startOfDay(ms) - startOfDay(now)) / DAY);
  const t = hasTime ? ' ' + timeFmt.format(ms) : '';
  if (days < 0) return days === -1 ? 'Yesterday' : `${-days} days late`;
  if (days === 0) return 'Today' + t;
  if (days === 1) return 'Tomorrow' + t;
  return dayFmt.format(ms) + t;
}

export function clock(ms: number): string {
  return timeFmt.format(ms);
}

export function day(ms: number): string {
  return dayFmt.format(ms);
}

export function minutesToClock(min: number): string {
  return `${String(Math.floor(min / 60)).padStart(2, '0')}:${String(min % 60).padStart(2, '0')}`;
}

export function clockToMinutes(s: string): number {
  const [h, m] = s.split(':').map(Number);
  return (h || 0) * 60 + (m || 0);
}
