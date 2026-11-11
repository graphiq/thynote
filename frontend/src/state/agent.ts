// Conversation with the assistant. The backend is stateless between
// requests; the conversation lives here and is sent along with each ask.
import { signal } from '@preact/signals';
import { Agent, message, on, type agent } from '../lib/api';
import { toast } from './feedback';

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
};

export type Approval = {
  id: string;
  runId: string;
  tool: string;
  action: string;
  reason: string;
  preview: string;
};

export const messages = signal<ChatMessage[]>([]);
export const running = signal<{ requestId: string; progress: string } | null>(null);
export const approvals = signal<Approval[]>([]);
export const undone = signal<Set<string>>(new Set());

const HISTORY_TURNS = 12;

on<{ kind: string; text: string; approval?: Approval }>('agent:event', (e) => {
  const r = running.peek();
  if (!r) return;
  if (e.kind === 'approval' && e.approval) approvals.value = [...approvals.peek(), e.approval];
  else running.value = { ...r, progress: e.text };
});

on<string>('agent:approval-expired', (id) => {
  approvals.value = approvals.peek().filter((a) => a.id !== id);
});

/** Send a request. mentions are ids of notes @mentioned in it (sent in full). */
export async function ask(prompt: string, mentions: string[] = []) {
  prompt = prompt.trim();
  if (!prompt || running.peek()) return;
  const history = messages
    .peek()
    .filter((m) => m.text)
    .slice(-HISTORY_TURNS)
    .map((m) => ({ role: m.role, content: m.text }));
  const requestId = crypto.randomUUID();
  messages.value = [...messages.peek(), { id: requestId + ':u', role: 'user', text: prompt }];
  running.value = { requestId, progress: 'Thinking' };
  try {
    const out = await Agent.Ask(requestId, history, prompt, mentions);
    if (out.status === 'cancelled') return;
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
