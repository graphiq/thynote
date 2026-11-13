import type { ComponentChildren } from 'preact';
import type { agent } from '../../lib/api';
import { openNote } from '../../state/notes';
import { linker } from './noteLinks';

type Linker = ReturnType<typeof linker>;

// Minimal, safe rendering of model output: paragraphs, bullet lists,
// **bold** and `code`. No HTML injection: everything is JSX text. Titles of
// notes the assistant touched become links.
function inline(s: string, links: Linker): ComponentChildren[] {
  return s.split(/(\*\*[^*]+\*\*|`[^`]+`|(?<![\w*])\*[^*\s][^*]*\*(?![\w*]))/g).map((part, i) => {
    if (part.startsWith('**') && part.endsWith('**')) return <strong key={i}>{linked(part.slice(2, -2), links)}</strong>;
    if (part.length > 2 && part.startsWith('*') && part.endsWith('*')) return <em key={i}>{linked(part.slice(1, -1), links)}</em>;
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
  let ordered = false;
  const flush = () => {
    if (list.length) {
      const items = list.map((l, i) => (
        <li key={i} dir="auto">
          {inline(l, links)}
        </li>
      ));
      blocks.push(
        ordered ? (
          <ol key={blocks.length} dir="auto">
            {items}
          </ol>
        ) : (
          <ul key={blocks.length} dir="auto">
            {items}
          </ul>
        ),
      );
      list = [];
    }
  };
  const lines = text.split('\n');
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].trim();
    // ``` fences: code keeps its layout; a fence without a language is
    // usually the model quoting text (e.g. what it wrote into a note).
    if (line.startsWith('```')) {
      flush();
      const lang = line.slice(3).trim();
      const body: string[] = [];
      for (i++; i < lines.length && !lines[i].trim().startsWith('```'); i++) body.push(lines[i]);
      const content = body.join('\n').replace(/^\n+|\n+$/g, '');
      if (!content) continue;
      blocks.push(
        lang ? (
          <pre key={blocks.length} class="rich-code" dir="ltr">
            <code>{content}</code>
          </pre>
        ) : (
          <blockquote key={blocks.length} class="rich-quote" dir="auto">
            {content.split('\n').map((l, k) => (
              <p key={k}>{inline(l.trim(), links)}</p>
            ))}
          </blockquote>
        ),
      );
      continue;
    }
    const bullet = line.match(/^([-*•]|\d+[.)])\s+(.*)$/);
    if (bullet) {
      const isNum = /\d/.test(bullet[1]);
      if (list.length && isNum !== ordered) flush();
      ordered = isNum;
      list.push(bullet[2]);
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
