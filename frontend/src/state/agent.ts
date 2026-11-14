// Conversation with the assistant. The backend is stateless between
// requests; the conversation lives here and is sent along with each ask.
import { signal } from '@preact/signals';
import { announce } from '../lib/a11y';
import { Agent, message, on, type agent } from '../lib/api';
import { toast } from './feedback';
import { current } from './notes';
import { view } from './ui';

export type ChatMessage = {
  id: string;
  role: 'user' | 'assistant';
  text: string;
  status?: string;
  hint?: string;
  runId?: string;
  actions?: agent.Action[];
  /** Notes the assistant found, read, changed or created: linked from the reply. */
  refs?: agent.Ref[];
  /** Notes @mentioned in a user message (their text went with it). */
  mentions?: { id: string; title: string }[];
};

/**
 * How an earlier user turn is replayed to the model: the words, plus a
 * short tag naming the notes it mentioned. A few tokens, not the full text
 * again, so follow-ups ("move them") can still act on those notes by id.
 */
function replay(m: ChatMessage): string {
  if (!m.mentions?.length) return m.text;
  const tags = m.mentions.map((n) => `"${n.title || 'Untitled'}" (id=${n.id})`).join(', ');
  return `${m.text}\n[Mentioned notes: ${tags}]`;
}

export type Approval = {
  id: string;
  runId: string;
  tool: string;
  action: string;
  reason: string;
  preview: string;
};

export const messages = signal<ChatMessage[]>([]);
/** The request in flight: what it's doing, and the reply so far as it streams (local models). */
export const running = signal<{ requestId: string; progress: string; partial?: string } | null>(null);
/** Text (and notes) to put in the composer, e.g. "Ask the assistant about these" from the tree. */
export const composerDraft = signal<{ text: string; notes: { id: string; title: string }[] } | null>(null);
export const approvals = signal<Approval[]>([]);
export const undone = signal<Set<string>>(new Set());

const HISTORY_TURNS = 12;
const RECENT_NOTES = 5;

/**
 * What the user is looking at: the open note (when the editor shows it)
 * and the notes recent replies were about, newest first. Ids only; the
 * backend looks them up. This is how "rename it" finds the note.
 */
function currentView() {
  const recent: string[] = [];
  for (const m of [...messages.peek()].reverse()) {
    for (const id of [...(m.refs ?? []).map((r) => r.noteId), ...(m.mentions ?? []).map((n) => n.id)]) {
      if (!recent.includes(id)) recent.push(id);
    }
    if (recent.length >= RECENT_NOTES) break;
  }
  return { openNote: view.peek() === 'note' ? (current.peek()?.id ?? '') : '', recent: recent.slice(0, RECENT_NOTES) };
}

on<{ kind: string; text: string; approval?: Approval }>('agent:event', (e) => {
  const r = running.peek();
  if (!r) return;
  if (e.kind === 'approval' && e.approval) {
    approvals.value = [...approvals.peek(), e.approval];
    announce(`Approval needed: ${e.approval.action}`);
  } else if (e.kind === 'text') {
    running.value = { ...r, partial: (r.partial ?? '') + e.text };
  } else {
    // A new step or a tool: text streamed so far was a lead-in, not the answer.
    running.value = { ...r, progress: e.text, partial: '' };
  }
});

on<string>('agent:approval-expired', (id) => {
  approvals.value = approvals.peek().filter((a) => a.id !== id);
});

/** Send a request. mentions are notes @mentioned in it (sent in full). */
export async function ask(prompt: string, mentions: { id: string; title: string }[] = []) {
  prompt = prompt.trim();
  if (!prompt || running.peek()) return;
  const history = messages
    .peek()
    .filter((m) => m.text)
    .slice(-HISTORY_TURNS)
    .map((m) => ({ role: m.role, content: m.role === 'user' ? replay(m) : m.text }));
  const requestId = crypto.randomUUID();
  const seeing = currentView();
  messages.value = [...messages.peek(), { id: requestId + ':u', role: 'user', text: prompt, mentions }];
  running.value = { requestId, progress: 'Thinking' };
  try {
    const out = await Agent.Ask(
      requestId,
      history,
      prompt,
      mentions.map((m) => m.id),
      seeing,
    );
    if (out.status === 'cancelled') return;
    announce(out.reply ? `Assistant: ${clip(out.reply)}` : out.hint ? `Assistant: ${out.hint}` : 'Assistant finished');
    messages.value = [
      ...messages.peek(),
      {
        id: requestId,
        role: 'assistant',
        text: out.reply,
        status: out.status,
        hint: out.hint,
        runId: out.runId,
        actions: out.actions ?? [],
        refs: out.refs ?? [],
      },
    ];
  } catch (e) {
    messages.value = [...messages.peek(), { id: requestId, role: 'assistant', text: '', status: 'failed', hint: message(e) }];
    announce(`The assistant failed: ${message(e)}`);
  } finally {
    running.value = null;
    approvals.value = [];
  }
}

export function cancel() {
  const r = running.peek();
  if (r) void Agent.Cancel(r.requestId);
}

export function resolve(id: string, decision: 'deny' | 'once' | 'run') {
  approvals.value = approvals.peek().filter((a) => a.id !== id);
  void Agent.Resolve(id, decision);
}

export async function undo(actionId: string) {
  try {
    await Agent.Undo(actionId);
    undone.value = new Set(undone.peek()).add(actionId);
  } catch (e) {
    toast(message(e));
  }
}

export function clear() {
  if (!running.peek()) messages.value = [];
}

/** Long replies are read up to a point; the rest is in the pane. */
const clip = (text: string) => {
  const plain = text.replace(/[*_`#>]/g, '').replace(/\[([^\]]*)\]\([^)]*\)/g, '$1');
  return plain.length > 600 ? plain.slice(0, 600) + '… (more in the assistant pane)' : plain;
};
