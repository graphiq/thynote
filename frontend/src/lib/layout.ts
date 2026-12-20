// How panes share the writing area: a tree whose leaves are pane ids and
// whose branches split their space in two. Plain data and pure functions; what
// the panes hold is in state/split.ts.

export type Side = 'left' | 'right' | 'top' | 'bottom';
export type Split = { dir: 'row' | 'column'; ratio: number; a: Layout; b: Layout };
/** A pane's id, or a split of two layouts. */
export type Layout = string | Split;

/** The smallest a pane gets, in the page's own pixels. */
export const MIN = { width: 240, height: 160 };

export const leaves = (l: Layout): string[] => (typeof l === 'string' ? [l] : [...leaves(l.a), ...leaves(l.b)]);

/** Put a new pane at one side of another, sharing its space equally. */
export function insert(l: Layout, at: string, side: Side, id: string): Layout {
  if (typeof l !== 'string') return { ...l, a: insert(l.a, at, side, id), b: insert(l.b, at, side, id) };
  if (l !== at) return l;
  const before = side === 'left' || side === 'top';
  return { dir: side === 'left' || side === 'right' ? 'row' : 'column', ratio: 0.5, a: before ? id : l, b: before ? l : id };
}

/** Take a pane out; the other half of its split gets the space. Null if it was the only one. */
export function remove(l: Layout, id: string): Layout | null {
  if (typeof l === 'string') return l === id ? null : l;
  const a = remove(l.a, id);
  const b = remove(l.b, id);
  if (a === null) return b;
  if (b === null) return a;
  return { ...l, a, b };
}

/** Two panes trade places. */
export function swap(l: Layout, x: string, y: string): Layout {
  if (typeof l === 'string') return l === x ? y : l === y ? x : l;
  return { ...l, a: swap(l.a, x, y), b: swap(l.b, x, y) };
}

/** The pane that gets the space of `id` when it goes: the nearest one in the other half of its split. */
export function neighbour(l: Layout, id: string): string | null {
  if (typeof l === 'string') return null;
  if (l.a === id) return leaves(l.b)[0];
  if (l.b === id) return leaves(l.a).at(-1)!;
  return neighbour(l.a, id) ?? neighbour(l.b, id);
}

/** Change how a split divides its space. `path` is the way to it from the top, such as "ab". */
export function setRatio(l: Layout, path: string, ratio: number): Layout {
  if (typeof l === 'string') return l;
  if (!path) return { ...l, ratio };
  const [side, rest] = [path[0] as 'a' | 'b', path.slice(1)];
  return { ...l, [side]: setRatio(l[side], rest, ratio) };
}

/** The least room a layout needs. */
export function needs(l: Layout): { width: number; height: number } {
  if (typeof l === 'string') return MIN;
  const [a, b] = [needs(l.a), needs(l.b)];
  return l.dir === 'row'
    ? { width: a.width + b.width, height: Math.max(a.height, b.height) }
    : { width: Math.max(a.width, b.width), height: a.height + b.height };
}

// ---------- where everything goes ----------

/** Position and size as CSS lengths, so panes follow the window without being measured. */
export type Box = { left: string; top: string; width: string; height: string };
/** A split's whole space, and where in it the divider is. */
export type Divider = { path: string; dir: Split['dir']; ratio: number; box: Box; at: string };

/** The whole writing area. */
export const ALL: Box = { left: '0px', top: '0px', width: '100%', height: '100%' };

export function arrange(layout: Layout): { panes: Map<string, Box>; dividers: Divider[] } {
  const panes = new Map<string, Box>();
  const dividers: Divider[] = [];
  const walk = (l: Layout, box: Box, path: string) => {
    if (typeof l === 'string') return void panes.set(l, box);
    const [pos, size] = l.dir === 'row' ? (['left', 'width'] as const) : (['top', 'height'] as const);
    // The first half's share of a space, with room left for what's in each half.
    const first = (space: string) => `clamp(${needs(l.a)[size]}px, ${space} * ${l.ratio}, ${space} - ${needs(l.b)[size]}px)`;
    const part = first(box[size]);
    dividers.push({ path, dir: l.dir, ratio: l.ratio, box, at: first('100%') });
    walk(l.a, { ...box, [size]: part }, path + 'a');
    walk(l.b, { ...box, [pos]: `(${box[pos]} + ${part})`, [size]: `(${box[size]} - ${part})` }, path + 'b');
  };
  walk(layout, ALL, '');
  return { panes, dividers };
}

/** The half of a box at one side. */
export function half(b: Box, side: Side): Box {
  const [pos, size] = side === 'left' || side === 'right' ? (['left', 'width'] as const) : (['top', 'height'] as const);
  const far = side === 'right' || side === 'bottom';
  return { ...b, [pos]: far ? `(${b[pos]} + ${b[size]} / 2)` : b[pos], [size]: `${b[size]} / 2` };
}

/** A box as styles: the lengths may be sums, which CSS only takes inside calc(). */
export const styleOf = (b: Box) => ({ left: `calc(${b.left})`, top: `calc(${b.top})`, width: `calc(${b.width})`, height: `calc(${b.height})` });
