---
name: thynote landing page
description: Cream paper, black ink, one rose highlighter; the app appears in its own noir colours as small moving figures.
colors:
  paper: "#fcfaf2"
  paper-2: "#f3f0e4"
  rule: "#e2decf"
  rule-strong: "#c9c4b3"
  ink: "#191817"
  ink-2: "#57534b"
  rose: "#d79aaa"
  rose-soft: "#f3dfe4"
  rose-deep: "#a4405a"
  noir: "#151012"
  noir-2: "#221c1e"
  noir-3: "#2c2527"
  noir-text: "#ece1e4"
  noir-text-2: "#ad9aa1"
  rose-ink: "#1a1013"
  noir-rule: "#75636a"
  noir-line: "rgb(238 214 222 / 0.1)"
  rose-wash: "rgb(215 154 170 / 0.14)"
  noir-rose: "#33262a"
typography:
  display:
    fontFamily: "Funnel Display, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(2.75rem, 7vw, 6rem)"
    fontWeight: 500
    lineHeight: 1.04
    letterSpacing: "-0.025em"
  heading:
    fontFamily: "Funnel Display, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(1.75rem, 3.2vw, 2.75rem)"
    fontWeight: 500
    lineHeight: 1.08
    letterSpacing: "-0.025em"
  combo:
    fontFamily: "ui-monospace, Cascadia Code, SF Mono, Consolas, monospace"
    fontSize: "clamp(2rem, 5.4vw, 4.5rem)"
    fontWeight: 400
    lineHeight: 1.2
  hero:
    fontFamily: "Funnel Display, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(2.25rem, 4.6vw, 4rem)"
    fontWeight: 500
    lineHeight: 1.04
    letterSpacing: "-0.025em"
  body:
    fontFamily: "Funnel Sans, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.0625rem"
    fontWeight: 400
    lineHeight: 1.6
  figure:
    fontFamily: "Funnel Sans, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.9rem"
    fontWeight: 400
    lineHeight: 1.4
  mono:
    fontFamily: "ui-monospace, Cascadia Code, SF Mono, Consolas, monospace"
    fontSize: "0.86em"
    fontWeight: 400
    lineHeight: 1.4
  title:
    fontFamily: "Funnel Display, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.2rem"
    fontWeight: 500
    lineHeight: 1.3
  small:
    fontFamily: "Funnel Sans, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.95rem"
    fontWeight: 400
    lineHeight: 1.5
  caption:
    fontFamily: "Funnel Sans, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.8rem"
    fontWeight: 400
    lineHeight: 1.4
  micro:
    fontFamily: "Funnel Sans, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.72rem"
    fontWeight: 400
    lineHeight: 1.4
rounded:
  xs: "4px"
  sm: "6px"
  md: "8px"
  lg: "10px"
  xl: "12px"
  2xl: "14px"
spacing:
  gutter: "clamp(20px, 4vw, 48px)"
  section: "clamp(72px, 9vw, 120px)"
  column-gap: "72px"
  figure-pad: "22px"
components:
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
    rounded: "{rounded.lg}"
    height: "48px"
    padding: "0 22px"
  button-primary-hover:
    backgroundColor: "{colors.rose}"
    textColor: "{colors.ink}"
  button-small:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
    rounded: "{rounded.lg}"
    height: "36px"
    padding: "0 16px"
  diagram-node:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    height: "52px"
    padding: "8px 14px"
  app-figure:
    backgroundColor: "{colors.noir}"
    textColor: "{colors.noir-text}"
    rounded: "{rounded.2xl}"
    padding: "22px"
  tag-meaning:
    backgroundColor: "{colors.rose}"
    textColor: "{colors.rose-ink}"
    rounded: "{rounded.sm}"
    padding: "1px 7px"
  keycap:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "3px 8px"
---

# thynote landing page

Scope: `site/` only. The app's own interface is a different system ("noir rose", `frontend/src/styles/tokens.css`); this file does not govern it. Source of truth for values is `site/site.css`.

## Overview

**Creative North Star: "A technical paper with live figures."**

The reference was Relace's earlier site: cream ground, black ink, sparse headings, small technical diagrams. thynote keeps that paper world and swaps the amber for the rose in its own logo. The page explains the product the way a good paper would: a claim, then a figure that moves.

Two worlds sit on the page and never blend. The **paper** (cream, ink, hairlines) is where the page talks. The **app** (noir panels) is where the product is shown, always in its real colours, always as a small drawn fragment rather than a screenshot. Rose is the only thing allowed in both.

**Key Characteristics:**

- Left-aligned, generous, mostly empty. One idea per screen.
- Hairline rules divide; nothing is boxed on paper except diagram nodes.
- Rose behaves like a highlighter: it sweeps across things, it never outlines them.
- Three ideas only: intuitive, light, private. Illustration and animation outrank text everywhere: each section is a figure with one short line under it (`.cap`), and no paragraph.
- Every figure demonstrates a README fact. Copy says what it does for you, not which engine does it.

## Colors

Strategy: restrained paper, with rose committed at page scale twice (the headline highlight and the closing field) and noir kept to the app figure.

| Token | Hex | Use |
|---|---|---|
| `paper` | `#fcfaf2` | Page ground |
| `paper-2` | `#f3f0e4` | Inline code, hovered segmented option |
| `rule` | `#e2decf` | Hairlines between sections and rows |
| `rule-strong` | `#c9c4b3` | Keycap edge, link underline |
| `ink` | `#191817` | Text, buttons, diagram strokes |
| `ink-2` | `#57534b` | Secondary text (7.2:1 on paper) |
| `rose` | `#d79aaa` | Highlighter fill, closing field, accents inside app figures |
| `rose-soft` | `#f3dfe4` | Connected "cloud" node |
| `rose-deep` | `#a4405a` | Small marks on paper: link hover underline |
| `noir` | `#151012` | The app figure |
| `noir-2` / `noir-3` | `#221c1e` / `#2c2527` | Raised surfaces inside noir |
| `noir-text` / `noir-text-2` | `#ece1e4` / `#ad9aa1` | Text on noir |
| `rose-ink` | `#1a1013` | Text on rose inside noir |
| `noir-rule` / `noir-line` | `#75636a` / `rgb(238 214 222 / 0.1)` | Outlines and hairlines on noir |
| `rose-wash` | `rgb(215 154 170 / 0.14)` | Active block, new note, @mention chip on noir |

**The Highlighter Rule.** Rose is a fill with ink on top (7.6:1). It is never a text colour on paper (2.2:1). On noir it may be text (8:1).

**The Two Worlds Rule.** Noir appears only where the app is being shown or quoted. Paper sections never get dark cards for decoration.

## Typography

- **Funnel Display 500** for `h1`/`h2`, FAQ questions and the wordmark. Tracking `-0.025em`, `text-wrap: balance`. Headings are full sentences ending in a full stop.
- **Funnel Sans 400/500** for everything else. Body `1.0625rem/1.6`, measure capped near 34–38em. Small steps: `0.95rem` controls, `0.9rem` figure text, `0.8rem` captions, `0.72rem` tags.
- **System monospace** only for keys, commands, file extensions and the previewed payload in the approval figure. Never for labels.
- Both faces are self-hosted variable fonts in `site/fonts/` (a privacy page makes no font request to a third party).
- No eyebrows, no uppercase tracked labels, no section numbers.

## Layout

- One column, max 1200px, gutter `clamp(20px, 4vw, 48px)`.
- Section rhythm is one value: `clamp(72px, 9vw, 120px)` above and below, separated by a 1px `rule`.
- Every section is the same shape: the figure first, full width, then a single short `h2` 48px below it. No body paragraphs outside the privacy band and the FAQ answers.
- Full-bleed is reserved for the painting and the rose close.
- Breakpoint: `860px` collapses every grid to one column, hides the nav links..

## Elevation & Depth

Paper is flat: depth comes from rules and space. Only things that belong to the app lift off the paper, with one soft, offset shadow:

- App figure: `0 28px 48px -28px rgb(25 24 23 / 0.45)`

No borders on shadowed elements, no glows, no glass.

Backdrop: the painting is the first screen. John Constable, *Cloud Study: Stormy Sunset*, 1821–22, National Gallery of Art, Washington, public domain (`.backdrop`, `img/constable-cloud-study.webp`), shown at full strength across the whole first viewport (`--first: clamp(620px, 100vh, 1040px)`). Illustration outranks text here: the hero carries only a smaller headline (max 4rem) and the two actions, set low on the canvas; no paragraph. Only the last fifth dissolves into the paper. It drifts very slowly (40s, scale 1 → 1.06). Text over it is `ink`. Keep the credit in the footer.

## Shapes

- Radii on one scale: 4px marks, 6px tags and keys, 8px nodes and small controls, 10px buttons and inputs, 12px bubble and cards inside figures, 14px figures. No pills.
- Diagram strokes are 1px ink. The "your computer" boundary is 1px dashed `rule-strong`.
- Icons are authored inline SVG, 16px, 1.5px round stroke, `currentColor`.

## Components

- **Primary button.** Ink, 48px (36px in the nav), 10px radius. On hover a rose layer (`::before`, `scaleX`) sweeps left to right behind the label and the text turns ink; the download arrow drops 2px. On the rose close, the sweep is paper.
- **Text link.** Underlined, `rule-strong` underline that turns `rose-deep` on hover.
- **The lock.** The private section's figure: one inline SVG (`viewBox 0 0 260 200`, max 260px wide). A padlock in ink line art with a `rose-soft` body, and two dashed `rule-strong` clouds either side. No labels. The caption carries the sentence.
- **App figure (the scene).** One noir panel, 14px radius, 22px padding, `aria-hidden` (the copy beside it carries the meaning). Schedule blocks across the top, then folders, note, tasks (`200px 1fr 250px`), panes divided by hairlines, never nested cards. Under 860px the folder tree is dropped. Rose marks meaningful state only: the current block, a due date, a tick.
- **The film.** `media/thynote-whats-new.mp4`, first thing under the hero, 16:9 in the demo's frame. It plays silently while on screen; "Play with sound" starts it again with its music, once. It is the only figure with controls, because it has sound. Its poster is also the link preview image.
- **Panes figure.** One noir panel (36vw tall, up to 430px): a list of four notes, then the panes. Each note is dragged from its row to an edge that fills with rose at 30%, and the panes make room. At rest, all four are open.
- **Sums.** Display type on paper at `clamp(1.3rem, 4.8vw, 4.25rem)`. Each sum types itself and its answer sweeps in on rose; then a formula's source is replaced by the drawn formula (MathML, no library). Answers must be what `frontend/src/lib/calc.ts` gives.
- **Locked note.** One noir panel, max 760px. A rose seam crosses the text and leaves mono noise behind it, then crosses back. Never call locked notes "secure" or "unbreakable": the encryption hasn't been reviewed by anyone else yet.
- **Strike list.** Display type at `clamp(2.5rem, 7vw, 6rem)`, `ink-2`, each struck by a 0.05em ink line drawn left to right; the last line is ink on a rose highlight. It is the section's figure, not a caption.
- **Shortcut combo.** One oversized `Ctrl` keycap, a second keycap and a label that cycle together through four shortcuts (K, N, J, F). Keycaps: mono, 1px border with a thick bottom edge, 14px radius. A visually hidden sentence carries the same four for screen readers.
- **Accordion.** Native `<details>`, all closed, answers of a sentence or two. Plus mark rotates 45° when open; height animates where `::details-content` is supported.

## Motion

Every animation is authored CSS on the page's own shapes. No libraries, no Lottie, no scroll-jacking, and nothing the visitor has to operate: the page is watched, not used. The only controls are links, the download button, the film's player and the FAQ.

| Name | Where | What happens |
|---|---|---|
| Highlighter sweep | Headline on load; "One file on your disk."; closing headline | Rose (ink on the close) sweeps behind the words via `background-size`, 1.1s |
| The scene | Under the hero | One 13s story: three lines type themselves; a found phrase is underlined; each task slides into Tasks as its line finishes; the note drops from "unfiled" into its folder; the toast appears; one tick lands in the note and in Tasks together; everything fades and starts again |
| Panes | Panes section | One 15s story: three notes are dragged in one after another, the panes split, all four hold, then it goes back to one |
| Sums | Maths section | Three lines, 2s apart, once: typed, then answered |
| Seam | Locked note | 11s loop: the shackle shuts, the seam crosses, the noise holds, and it opens again |
| Strike | Light section | "An account", "A server", "Tracking" are struck through one after another (0.7s each, 450ms apart), then the last line is highlighted |
| The lock | Private section | The shackle lifts and drops shut (6s loop). Then a rose dot leaves each cloud, travels about 34 units toward the lock and fades before reaching it |
| Combo | Shortcuts | `Ctrl` taps every 2.5s; the letter key and its label swap upward in step, four turns in a 10s loop |

Rules:

- **One scene, one clock.** The scene's parts share `--play: 13s` and are sequenced by keyframe percentages; a wrapper fades the whole thing out so the reset is never seen.
- **Resting state is the finished state.** Base CSS shows every figure complete; keyframes animate *from* hidden. With `prefers-reduced-motion`, or without JS, everything is visible and still.
- **Play on screen only.** `site.js` adds `.play` to a `.fig` while it is in view; otherwise it holds on its first frame.
- **Each section moves once, in its own way.** Typing for intuition, striking out for lightness, dots that circle and never get out for privacy. No shared fade-up, no text sliding in.
- Easing: `cubic-bezier(0.2, 0.8, 0.2, 1)`; typing uses `steps()`. The spring `cubic-bezier(0.34, 1.32, 0.64, 1)` is only on the button arrow.

## Do's and Don'ts

- Do keep rose as a fill. Do let it sweep.
- Do show the app only in noir, only as a drawn fragment, and keep the footer note saying so until real screenshots exist.
- Do write headings as plain sentences and keep every claim traceable to `README.md` or `docs/ARCHITECTURE.md`.
- Do give a new figure a finished resting state first, then animate towards it.
- Don't set rose text on paper, add a second accent, or use gradients, glass or glow.
- Don't put cards on paper. Use a rule and space.
- Don't add eyebrows, numbered sections, stat blocks, testimonials or logos the product does not have.
- Don't load fonts, scripts, images or analytics from a third party; the artwork is self-hosted.
- Don't add a second image, or let the artwork run under the figures or the close.
- Don't present planned features (sync, backlinks, streaming) as available.
- Don't name engines, file formats or algorithms in headings or figure labels; that belongs in the docs.
- Don't add toggles or inputs. If it needs operating, it is not for this page.
- Don't add a paragraph under a figure. If the figure needs explaining, redraw the figure.

## Architecture page (`architecture.html`)

The one page meant to be operated rather than watched. The landing page's "no demos, toggles or inputs" rule doesn't apply here; everything else does (paper and ink, rose as a fill, noir only for the app, no third-party anything). Styles in `arch.css`, figures drawn by `arch.js` from data at the top of each block. Every fact comes from `docs/ARCHITECTURE.md`; change both together.

- **The map.** One SVG: the interface row in noir (it *is* the app), Go packages on paper, storage on `paper-2`, cloud on `rose-soft`, and a dashed `rule-strong` boundary for "Your computer". Wires are 1px orthogonal paths through the gaps between columns, so none crosses a card. Clicking a part fills it with rose, darkens its wires, and opens a noir drawer (bottom sheet under 860px) with what it does, its path, a few facts, and buttons for what it talks to. Esc closes it.
- **Flows.** Nine buttons, one at a time. A rose packet travels the wires edge by edge, the live wire marches in `rose-deep`, and visited parts stay lit. One plain sentence per step in the narration line. Esc or Stop ends it.
- **Figures below**, each with one short heading under it: the assistant's loop (stepper, auto-advances while on screen), the approval gate (Local / Cloud switch), passages in a long journal (three questions), search fusion (two lists merging), the model lease (a timeline), note versions (pick one to read it), and the measured numbers (before in `rule-strong`, after in ink, every chart also as a table).
- With reduced motion, nothing travels or auto-advances; every figure shows its finished state and still responds to clicks.
