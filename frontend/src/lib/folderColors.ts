// Folder colours: muted tints so they never compete with the rose accent.
// Automatic by depth (top-level folders one tint, their subfolders the
// next, …); a folder can override it.
export const FOLDER_COLORS = [
  { key: 'slate', label: 'Slate' },
  { key: 'sage', label: 'Sage' },
  { key: 'sand', label: 'Sand' },
  { key: 'lilac', label: 'Lilac' },
  { key: 'teal', label: 'Teal' },
  { key: 'clay', label: 'Clay' },
] as const;

const keys = new Set<string>(FOLDER_COLORS.map((c) => c.key));

/** The colour key a folder shows: its override, else the one for its depth. */
export function folderColor(path: string, override?: string): string {
  if (override && keys.has(override)) return override;
  const depth = path ? path.split('/').length - 1 : 0;
  return FOLDER_COLORS[depth % FOLDER_COLORS.length].key;
}

/** CSS colour for a key, from the design tokens. */
export const colorVar = (key: string) => `var(--folder-${key})`;
