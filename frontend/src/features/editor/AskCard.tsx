// "Ask about a selection": one request about the selected text, answered in
// a card under it. Only the selection and the request are sent (no tools,
// no other notes), to the model chosen in Settings, and the card says
// where before anything leaves.
import type { Signal } from '@preact/signals';
import type { JSONContent } from '@tiptap/core';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Agent, message } from '../../lib/api';
import { focusOnMount } from '../../lib/focus';
import { onEscape } from '../../lib/keys';
import { toast } from '../../state/feedback';
import { config, providers } from '../../state/settings';
import { Icon } from '../../ui/Icon';
import { RichText } from '../agent/RichText';
import { place } from '../../lib/zoom';
import { usePane } from './pane';
import { ollamaPlace, placeOf, type Place } from '../../lib/where';

export type AskTarget = { id: number; text: string; insertAt: number; x: number; top: number; bottom: number };

const presets = [
  { label: 'Explain', request: 'Explain this simply, as if teaching it.' },
  { label: 'Summarise', request: 'Summarise this in a few short bullet points.' },
  { label: 'Quiz me', request: 'Write 3 short quiz questions on this. Put all the answers after the questions.' },
];

/** Where the selection would go, in plain words. */
function destination(): { label: string; local: boolean } {
  const c = config.value;
  if (!c) return { label: '', local: true };
  const here = (model: string, place: Place) =>
    place === 'server' ? { label: `Your server · ${model}`, local: true } : { label: `On this device · ${model}`, local: true };
  if (c.selectionModel === 'local') return here(c.localModel, ollamaPlace(providers.value));
  const p = providers.value.find((x) => x.id === c.chatProvider);
  if (!p || p.locality === 'local') return here(c.chatModel, placeOf(p));
  return { label: `Sent to ${p.name} · ${c.chatModel}`, local: false };
}

/** Put a card under the selection, inside the writing area; above it when there's no room below. */
export function placeCard(el: HTMLElement | null, at: { x: number; top: number; bottom: number }) {
  if (!el) return;
  const area = (el.closest('.stage') ?? document.body).getBoundingClientRect();
  const { width, height } = el.getBoundingClientRect();
  const below = at.bottom + 10;
  place(
    el,
    Math.max(area.left + 12, Math.min(at.x - width / 2, area.right - width - 12)),
    below + height <= window.innerHeight - 12 ? below : Math.max(area.top + 12, at.top - height - 10),
  );
}

export function AskCard({ target }: { target: Signal<AskTarget | null> }) {
  const t = target.value;
  return t ? <Card key={t.id} target={t} onClose={() => (target.value = null)} /> : null;
}

type Phase = { kind: 'pick' } | { kind: 'running'; id: string } | { kind: 'done'; reply: string } | { kind: 'error'; text: string };

function Card({ target, onClose }: { target: AskTarget; onClose: () => void }) {
  const pane = usePane();
  const [phase, setPhase] = useState<Phase>({ kind: 'pick' });
  const [question, setQuestion] = useState('');
  const ref = useRef<HTMLDivElement>(null);
  const where = destination();

  const close = () => {
    if (phase.kind === 'running') void Agent.Cancel(phase.id);
    onClose();
  };
  useEffect(() => onEscape(close), [phase]);

  // Fixed under the selection, kept inside the writing area like the toolbar.
  useLayoutEffect(() => {
    placeCard(ref.current, target);
  });

  const run = async (request: string) => {
    const id = crypto.randomUUID();
    setPhase({ kind: 'running', id });
    try {
      const out = await Agent.AskSelection(id, request, target.text);
      if (out.status === 'cancelled') return;
      if (out.status !== 'done' || !out.reply) setPhase({ kind: 'error', text: out.hint || "Couldn't answer that." });
      else setPhase({ kind: 'done', reply: out.reply });
    } catch (e) {
      setPhase({ kind: 'error', text: message(e) });
    }
  };

  const insert = (reply: string) => {
    pane.editor.peek()?.chain().focus().insertContentAt(target.insertAt, toNodes(reply)).run();
    onClose();
  };

  return (
    <div class="ask-card" ref={ref} role="dialog" aria-label="Ask about the selection">
      <div class="ask-head">
        <Icon name="assistant" size={15} />
        <span class="ask-title">Ask about this</span>
        <span class="ask-where" data-local={where.local} title={where.local ? (where.label.startsWith('Your server') ? 'Sent only to your own server' : 'Nothing leaves this device') : 'Only the selection and your request are sent'}>
          <Icon name={where.local ? 'lock' : 'cloud'} size={13} />
          {where.label}
        </span>
        <button class="ask-close" title="Close (Esc)" onClick={close}>
          <Icon name="close" size={13} />
        </button>
      </div>

      {phase.kind === 'pick' && (
        <>
          <div class="ask-presets">
            {presets.map((p) => (
              <button key={p.label} class="ask-preset" onClick={() => void run(p.request)}>
                {p.label}
              </button>
            ))}
          </div>
          <input
            class="ask-input"
            ref={focusOnMount}
            placeholder="Or ask anything about it…"
            aria-label="Ask about the selection"
            dir="auto"
            value={question}
            onInput={(e) => setQuestion(e.currentTarget.value)}
            onKeyDown={(e) => e.key === 'Enter' && question.trim() && void run(question.trim())}
          />
        </>
      )}

      {phase.kind === 'running' && (
        <div class="ask-running">
          <Thinking local={where.local} />
          <button class="quiet-btn" onClick={close}>
            Stop
          </button>
        </div>
      )}

      {phase.kind === 'error' && (
        <div class="ask-running">
          <span class="status-error">{phase.text}</span>
          <button class="quiet-btn" onClick={() => setPhase({ kind: 'pick' })}>
            Try again
          </button>
        </div>
      )}

      {phase.kind === 'done' && (
        <>
          <div class="ask-answer">
            <RichText text={phase.reply} />
          </div>
          <div class="ask-actions">
            <button class="quiet-btn" data-strong onClick={() => insert(phase.reply)}>
              Insert below
            </button>
            <button
              class="quiet-btn"
              onClick={() => void navigator.clipboard.writeText(phase.reply).then(() => toast('Copied', { tone: 'state', icon: 'check' }))}
            >
              Copy
            </button>
            <button class="quiet-btn" onClick={() => setPhase({ kind: 'pick' })}>
              Ask something else
            </button>
          </div>
        </>
      )}
    </div>
  );
}

/** The model's short markdown (paragraphs, bullets, numbers, **bold**, `code`) as editor content. */
function toNodes(reply: string): JSONContent[] {
  const inline = (s: string): JSONContent[] =>
    s
      .split(/(\*\*[^*]+\*\*|`[^`]+`)/g)
      .filter(Boolean)
      .map((part) => {
        if (part.startsWith('**') && part.endsWith('**')) return { type: 'text', text: part.slice(2, -2), marks: [{ type: 'bold' }] };
        if (part.startsWith('`') && part.endsWith('`')) return { type: 'text', text: part.slice(1, -1), marks: [{ type: 'code' }] };
        return { type: 'text', text: part };
      });
  const out: JSONContent[] = [];
  let list = null as JSONContent | null;
  for (const raw of reply.split('\n')) {
    const line = raw.trim();
    const bullet = line.match(/^[-*•]\s+(.*)$/);
    const numbered = line.match(/^\d+[.)]\s+(.*)$/);
    const item = bullet?.[1] ?? numbered?.[1];
    if (item !== undefined) {
      const type = bullet ? 'bulletList' : 'orderedList';
      if (list?.type !== type) out.push((list = { type, content: [] }));
      list.content!.push({ type: 'listItem', content: [{ type: 'paragraph', content: inline(item) }] });
      continue;
    }
    list = null;
    if (line) out.push({ type: 'paragraph', content: inline(line.replace(/^#{1,4}\s+/, '')) });
  }
  return out;
}

/** "Thinking…", and after a few seconds, why it might be slow. */
function Thinking({ local }: { local: boolean }) {
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    const t = window.setTimeout(() => setSlow(true), 4000);
    return () => clearTimeout(t);
  }, []);
  return (
    <span class="ask-thinking">
      {slow ? (local ? 'Loading the model; the first answer can take a little longer…' : 'Still waiting for the answer…') : 'Thinking…'}
    </span>
  );
}
