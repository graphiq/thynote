/**
 * Focus an element when it mounts. Preact's autoFocus only works on page
 * load, not for elements created later (overlays, popovers, forms).
 * A stable module-level ref callback runs once per mount.
 */
export const focusOnMount = (el: HTMLElement | null) => {
  if (el) requestAnimationFrame(() => el.focus());
};
