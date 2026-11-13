// Zoom (Ctrl + / Ctrl − / Ctrl 0, or Ctrl + wheel). The app scales the page
// itself with CSS zoom: the webview's own zoom keys are disabled by Wails in
// production builds, and there is no API to set it.
//
// One catch: pointer positions and getBoundingClientRect() are in screen
// (zoomed) pixels, but a fixed element's left/top are scaled by the zoom.
// Popups placed at the pointer therefore go through place(), which converts.

export const ZOOM_STEPS = [0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2];

let current = 1;

export const zoomLevel = () => current;

export function applyZoom(z: number) {
  current = z;
  document.documentElement.style.zoom = z === 1 ? '' : String(z);
}

/** The next step up (1) or down (-1) from z. */
export function stepZoom(z: number, dir: 1 | -1): number {
  if (dir > 0) return ZOOM_STEPS.find((s) => s > z + 0.001) ?? ZOOM_STEPS[ZOOM_STEPS.length - 1];
  return [...ZOOM_STEPS].reverse().find((s) => s < z - 0.001) ?? ZOOM_STEPS[0];
}

/** Position a fixed element at screen coordinates (as from clientX or a rect). */
export function place(el: HTMLElement, left: number, top: number) {
  el.style.left = `${left / current}px`;
  el.style.top = `${top / current}px`;
}
