// Web links: what counts as an address, and opening one in the browser.
import { BrowserOpenURL } from '../../wailsjs/runtime/runtime';

/** An address as typed, made whole ("example.com" → "https://example.com"); '' if it isn't one. */
export function webAddress(raw: string): string {
  const s = raw.trim();
  if (/^(https?:\/\/|mailto:)\S+$/i.test(s)) return s;
  if (/^[^\s@/:]+@[^\s@/:]+\.[^\s@/:]+$/.test(s)) return `mailto:${s}`;
  if (/^[\p{L}\p{N}-]+(\.[\p{L}\p{N}-]+)*\.\p{L}{2,}(:\d+)?([/?#]\S*)?$/u.test(s)) return `https://${s}`;
  return '';
}

/**
 * Open a link in the browser; anything but a web or mail address is ignored.
 * Wails silently refuses addresses with characters a shell could read, such
 * as the brackets in many Wikipedia links, so those are percent-encoded.
 */
export function openLink(href: string) {
  const url = webAddress(href);
  if (url) BrowserOpenURL(url.replace(/[;|`$\\<>*{}[\]()~!]/g, (c) => `%${c.charCodeAt(0).toString(16).toUpperCase()}`));
}
