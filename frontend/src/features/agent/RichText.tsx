import type { ComponentChildren } from 'preact';
import type { agent } from '../../lib/api';
import { openNote } from '../../state/notes';
import { linker } from './noteLinks';

type Linker = ReturnType<typeof linker>;

// Minimal, safe rendering of model output: paragraphs, bullet lists,
// **bold** and `code`. No HTML injection: everything is JSX text. Titles of
// notes the assistant touched become links.
function inline(s: string, links: Linker): ComponentChildren[] {
  return s.split(/(\*\*[^*]+\*\*|`[^`]+`)/g).map((part, i) => {
    if (part.startsWith('**') && part.endsWith('**')) return <strong key={i}>{linked(part.slice(2, -2), links)}</strong>;
    if (part.startsWith('`') && part.endsWith('`')) return <code key={i}>{part.slice(1, -1)}</code>;
    return linked(part, links);
  });
}

function linked(text: string, links: Linker): ComponentChildren {
  if (!links) return text;
  return links.split(text).map((piece, i) =>
    typeof piece === 'string' ? (
      piece
    ) : (
      <button key={i} class="note-link" title="Open note" onClick={() => void openNote(piece.id)}>
        {piece.title}
      </button>
    ),
  );
}

export function RichText({ text, refs }: { text: string; refs?: agent.Ref[] }) {
  const links = linker(refs);
  const blocks: ComponentChildren[] = [];
  let list: string[] = [];
  const flush = () => {
    if (list.length) {
      blocks.push(
        <ul key={blocks.length} dir="auto">
          {list.map((l, i) => (
            <li key={i} dir="auto">
              {inline(l, links)}
            </li>
          ))}
        </ul>,
      );
      list = [];
    }
  };
  for (const raw of text.split('\n')) {
    const line = raw.trim();
    const bullet = line.match(/^(?:[-*•]|\d+[.)])\s+(.*)$/);
    if (bullet) {
      list.push(bullet[1]);
      continue;
    }
    flush();
    if (!line) continue;
    const heading = line.match(/^#{1,4}\s+(.*)$/);
    blocks.push(
      heading ? (
        <p key={blocks.length} dir="auto">
          <strong>{inline(heading[1], links)}</strong>
        </p>
      ) : (
        <p key={blocks.length} dir="auto">
          {inline(line, links)}
        </p>
      ),
    );
  }
  flush();
  return <div class="rich">{blocks}</div>;
}
