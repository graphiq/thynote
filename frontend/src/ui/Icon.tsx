// Phosphor icons, imported one by one so only these are bundled.
// Objects (folder, note, calendar…) use duotone. Bare glyphs (+, ×, ✓,
// carets, arrows) use the regular weight: same line, but no tonal backdrop,
// which on a glyph reads as a stray square.
import back from '@phosphor-icons/core/regular/caret-left.svg?raw';
import caret from '@phosphor-icons/core/regular/caret-right.svg?raw';
import check from '@phosphor-icons/core/regular/check.svg?raw';
import close from '@phosphor-icons/core/regular/x.svg?raw';
import plus from '@phosphor-icons/core/regular/plus.svg?raw';
import arrowUp from '@phosphor-icons/core/regular/arrow-up.svg?raw';
import download from '@phosphor-icons/core/regular/download-simple.svg?raw';
import upload from '@phosphor-icons/core/regular/upload-simple.svg?raw';
import undo from '@phosphor-icons/core/regular/arrow-u-up-left.svg?raw';
import collapse from '@phosphor-icons/core/regular/arrows-in-line-vertical.svg?raw';
import more from '@phosphor-icons/core/bold/dots-three-bold.svg?raw';
import tasks from '@phosphor-icons/core/regular/list-checks.svg?raw';
import bold from '@phosphor-icons/core/regular/text-b.svg?raw';
import italic from '@phosphor-icons/core/regular/text-italic.svg?raw';
import strike from '@phosphor-icons/core/regular/text-strikethrough.svg?raw';
import code from '@phosphor-icons/core/regular/code.svg?raw';
import heading from '@phosphor-icons/core/regular/text-h.svg?raw';
import checkSquare from '@phosphor-icons/core/regular/check-square.svg?raw';
import paperclip from '@phosphor-icons/core/regular/paperclip.svg?raw';
import link from '@phosphor-icons/core/regular/link.svg?raw';
import splitRight from '@phosphor-icons/core/regular/square-split-horizontal.svg?raw';
import splitDown from '@phosphor-icons/core/regular/square-split-vertical.svg?raw';
import superscript from '@phosphor-icons/core/regular/text-superscript.svg?raw';

import books from '@phosphor-icons/core/duotone/books-duotone.svg?raw';
import calendar from '@phosphor-icons/core/duotone/calendar-blank-duotone.svg?raw';
import chart from '@phosphor-icons/core/duotone/chart-bar-duotone.svg?raw';
import circle from '@phosphor-icons/core/duotone/circle-duotone.svg?raw';
import clock from '@phosphor-icons/core/duotone/clock-duotone.svg?raw';
import cloud from '@phosphor-icons/core/duotone/cloud-duotone.svg?raw';
import cpu from '@phosphor-icons/core/duotone/cpu-duotone.svg?raw';
import file from '@phosphor-icons/core/duotone/file-duotone.svg?raw';
import smiley from '@phosphor-icons/core/duotone/smiley-duotone.svg?raw';
import palette from '@phosphor-icons/core/duotone/palette-duotone.svg?raw';
import eye from '@phosphor-icons/core/duotone/eye-duotone.svg?raw';
// Folders are our own, rounder than Phosphor's (ui/icons), in the same duotone style.
import folder from './icons/folder-round.svg?raw';
import folderOpen from './icons/folder-open-round.svg?raw';
import folderPlus from './icons/folder-plus-round.svg?raw';
import gear from '@phosphor-icons/core/duotone/gear-six-duotone.svg?raw';
import lock from '@phosphor-icons/core/duotone/lock-simple-duotone.svg?raw';
import note from '@phosphor-icons/core/duotone/note-duotone.svg?raw';
import pencil from '@phosphor-icons/core/duotone/pencil-simple-duotone.svg?raw';
import search from '@phosphor-icons/core/duotone/magnifying-glass-duotone.svg?raw';
import server from '@phosphor-icons/core/duotone/hard-drives-duotone.svg?raw';
import sidebar from '@phosphor-icons/core/duotone/sidebar-simple-duotone.svg?raw';
import sliders from '@phosphor-icons/core/duotone/sliders-horizontal-duotone.svg?raw';
import spark from '@phosphor-icons/core/duotone/sparkle-duotone.svg?raw';
import assistant from '@phosphor-icons/core/duotone/chat-circle-dots-duotone.svg?raw'; // Decim, the assistant
import stop from '@phosphor-icons/core/duotone/stop-duotone.svg?raw';
import trash from '@phosphor-icons/core/duotone/trash-duotone.svg?raw';
import tray from '@phosphor-icons/core/duotone/tray-duotone.svg?raw';
import write from '@phosphor-icons/core/duotone/note-pencil-duotone.svg?raw';

const raw = {
  assistant,
  bold, italic, strike, code, heading, checkSquare, paperclip, file, superscript, smiley, palette,
  arrowUp, back, books, calendar, caret, chart, check, circle, clock, close, cloud, collapse, cpu,
  download, eye, folder, folderOpen, folderPlus, gear, link, lock, more, note, pencil, plus, search,
  server, sidebar, sliders, spark, splitDown, splitRight, stop, tasks, trash, tray, undo, upload, write,
};

export type IconName = keyof typeof raw;

// Keep only the inner paths; the wrapper <svg> is ours.
const inner = Object.fromEntries(
  Object.entries(raw).map(([k, svg]) => [k, svg.slice(svg.indexOf('>') + 1, svg.lastIndexOf('</svg>'))]),
) as Record<IconName, string>;

export function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return (
    <svg
      class="icon"
      width={size}
      height={size}
      viewBox="0 0 256 256"
      fill="currentColor"
      aria-hidden="true"
      dangerouslySetInnerHTML={{ __html: inner[name] }}
    />
  );
}
