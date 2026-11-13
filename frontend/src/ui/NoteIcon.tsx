// Icons a note can wear: a curated set from the app's own (Phosphor
// duotone) icons, so they match everything else and sit on the text line.
import { Icon } from './Icon';

const files = import.meta.glob(
  '../../node_modules/@phosphor-icons/core/assets/duotone/{note,book,book-open,notebook,bookmark-simple,graduation-cap,flask,atom,function,math-operations,calculator,pi,dna,microscope,scales,code,terminal-window,cpu,database,bug,brain,lightbulb,sparkle,star,heart,fire,leaf,plant,tree,sun,moon,cloud,lightning,globe,map-pin,airplane,car,house,briefcase,chart-line,chart-bar,target,trophy,flag,calendar-blank,clock,alarm,check-circle,list-checks,chat-circle,envelope,phone,users,user,music-notes,film-strip,camera,image,paint-brush,palette,pencil-simple,pen-nib,coffee,pizza,shopping-cart,barbell,first-aid,money,gift,game-controller,puzzle-piece,rocket,wrench,gear,lock,key,question,warning,info}-duotone.svg',
  { query: '?raw', import: 'default', eager: true },
) as Record<string, string>;

// In these, the faint duotone layer is a box behind the symbol rather than a
// fill of the object, so next to a title it reads as a stray background.
// They're shown as plain line icons instead.
const BACKDROP = new Set(['function', 'math-operations', 'pi', 'code', 'chart-line', 'list-checks']);

const inner = new Map<string, string>();
for (const [path, svg] of Object.entries(files)) {
  const name = path.slice(path.lastIndexOf('/') + 1).replace('-duotone.svg', '');
  let body = svg.slice(svg.indexOf('>') + 1, svg.lastIndexOf('</svg>'));
  if (BACKDROP.has(name)) body = body.replace(/<[^>]*opacity="0\.2"[^>]*\/>/g, '');
  inner.set(name, body);
}

/** Names in picker order (roughly: study, science, tech, mind, nature, life, tools). */
export const NOTE_ICONS = [
  'note', 'book', 'book-open', 'notebook', 'bookmark-simple', 'graduation-cap', 'flask', 'atom', 'function', 'math-operations',
  'calculator', 'pi', 'dna', 'microscope', 'scales', 'code', 'terminal-window', 'cpu', 'database', 'bug', 'brain', 'lightbulb',
  'sparkle', 'star', 'heart', 'fire', 'leaf', 'plant', 'tree', 'sun', 'moon', 'cloud', 'lightning', 'globe', 'map-pin', 'airplane',
  'car', 'house', 'briefcase', 'chart-line', 'chart-bar', 'target', 'trophy', 'flag', 'calendar-blank', 'clock', 'alarm',
  'check-circle', 'list-checks', 'chat-circle', 'envelope', 'phone', 'users', 'user', 'music-notes', 'film-strip', 'camera',
  'image', 'paint-brush', 'palette', 'pencil-simple', 'pen-nib', 'coffee', 'pizza', 'shopping-cart', 'barbell', 'first-aid',
  'money', 'gift', 'game-controller', 'puzzle-piece', 'rocket', 'wrench', 'gear', 'lock', 'key', 'question', 'warning', 'info',
].filter((n) => inner.has(n));

/** A note's icon; falls back to the default note icon. size may be px or a CSS length ("0.9em"). */
export function NoteIcon({ name, size = 15 }: { name?: string; size?: number | string }) {
  const svg = name ? inner.get(name) : undefined;
  if (!svg) return typeof size === 'number' ? <Icon name="note" size={size} /> : <Icon name="note" size={16} />;
  return (
    <svg class="icon" width={size} height={size} viewBox="0 0 256 256" fill="currentColor" aria-hidden="true" dangerouslySetInnerHTML={{ __html: svg }} />
  );
}
