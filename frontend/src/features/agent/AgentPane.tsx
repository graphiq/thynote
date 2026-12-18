import { useEffect, useRef, useState } from 'preact/hooks';
import { onEscape } from '../../lib/keys';
import { usePresence } from '../../lib/presence';
import { useSignalEffect } from '@preact/signals';
import { Agent } from '../../lib/api';
import { approvals, ask, clear, messages, running } from '../../state/agent';
import { chatProfile, config } from '../../state/settings';
import { agentOpen, go, settingsTab } from '../../state/ui';
import { Icon } from '../../ui/Icon';
import { PaneResizer } from '../../ui/PaneResizer';
import { placeOf } from '../../lib/where';
import { ApprovalCard } from './ApprovalCard';
import { MessageView } from './MessageView';
import { RichText } from './RichText';
import { Composer } from './Composer';
import './agent.css';
import { ASSISTANT } from '../../lib/assistant';
import { greeting } from '../../lib/decim';
import { activeContext } from '../../state/context';

export function AgentPane() {
  const open = agentOpen.value;
  // Load a local model while the user types, not after they send.
  useEffect(() => {
    if (open) void Agent.Warm().catch(() => {});
  }, [open]);
  const { mounted } = usePresence(open, 340); // the contents slide out before they go
  return (
    <aside class="agent-pane" data-open={open} aria-label={`${ASSISTANT}, the assistant`} inert={!open}>
      {mounted && <PaneBody />}
      <PaneResizer pane="agent" label={`Resize ${ASSISTANT}'s pane`} />
    </aside>
  );
}

function PaneBody() {
  const scroller = useRef<HTMLDivElement>(null);

  // Keep the newest message in view as the conversation grows.
  useSignalEffect(() => {
    messages.value;
    approvals.value;
    running.value;
    requestAnimationFrame(() => scroller.current?.scrollTo({ top: scroller.current.scrollHeight, behavior: 'smooth' }));
  });

  const empty = messages.value.length === 0 && !running.value;
  return (
    <div class="pane-inner">
      <header class="pane-head">
        <ModelBadge />
        <div class="pane-head-actions">
          {messages.value.length > 0 && !running.value && (
            <button class="quiet-btn" onClick={clear}>
              New chat
            </button>
          )}
          <button class="icon-btn" title="Close" onClick={() => (agentOpen.value = false)}>
            <Icon name="close" />
          </button>
        </div>
      </header>

      <div class="pane-scroll" ref={scroller} role="log" aria-label="Conversation">
        {empty && <EmptyState />}
        {messages.value.map((m) => (
          <MessageView key={m.id} message={m} />
        ))}
        {approvals.value.map((a) => (
          <ApprovalCard key={a.id} approval={a} />
        ))}
        {running.value && approvals.value.length === 0 && <InFlight partial={running.value.partial} progress={running.value.progress} />}
      </div>

      <Composer />
    </div>
  );
}

/** The assistant's name, with its brain (the model) one click away. */
function ModelBadge() {
  const p = chatProfile.value;
  const model = config.value?.chatModel ?? '';
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const outside = (e: MouseEvent) => !box.current?.contains(e.target as Node) && setOpen(false);
    window.addEventListener('mousedown', outside, true);
    const off = onEscape(() => setOpen(false));
    return () => {
      window.removeEventListener('mousedown', outside, true);
      off();
    };
  }, [open]);
  if (!p) return <span />;
  const place = placeOf(p);
  return (
    <div class="persona" ref={box}>
      <button class="persona-name" aria-expanded={open} aria-haspopup="dialog" title={`${ASSISTANT}'s brain`} onClick={() => setOpen(!open)}>
        {/* No icon: the top bar's toggle, right beside it, already shows the assistant's. */}
        {ASSISTANT}
        <span class="persona-where">
          <Icon name={place === 'device' ? 'lock' : place === 'server' ? 'server' : 'cloud'} size={13} />
          {place === 'device' ? 'on this device' : place === 'server' ? 'your server' : `${p.name} cloud`}
        </span>
      </button>
      {open && (
        <div class="persona-brain" role="dialog" aria-label={`${ASSISTANT}'s brain`}>
          <span class="label">{ASSISTANT}'s brain</span>
          <span class="persona-model">{model}</span>
          <span class="muted">
            {place === 'device'
              ? `Runs on this computer with ${p.name}. Nothing leaves the device.`
              : place === 'server'
                ? `Runs with ${p.name} on your own server. Notes it reads go there and nowhere else.`
                : `Runs on ${p.name}'s servers. Notes it reads are sent there, after you approve.`}
          </span>
          <button class="quiet-btn" data-strong onClick={() => (setOpen(false), (settingsTab.value = 'assistant'), go('settings'))}>
            Change model
          </button>
        </div>
      )}
    </div>
  );
}

const suggestions = [
  'What did I write about this week?',
  'What tasks are due soon?',
  'Summarise my notes from today',
];

function EmptyState() {
  const [hello] = useState(() => greeting(activeContext.peek()));
  return (
    <div class="pane-empty stagger">
      <p class="pane-empty-title">{hello}</p>
      <p class="muted">I search, read, file and write your notes and tasks. I usually get it right, and anything I change can be undone.</p>
      <div class="pane-suggestions">
        {suggestions.map((s) => (
          <button key={s} class="suggestion" onClick={() => void ask(s)}>
            {s}
          </button>
        ))}
      </div>
    </div>
  );
}


/**
 * The reply as it's being written (local models stream), or what the
 * assistant is doing. Text that looks like a tool call the model typed out
 * ("{"name": …}") isn't shown: it's about to become an action, not prose.
 */
function InFlight({ partial, progress }: { partial?: string; progress: string }) {
  const text = partial?.trimStart() ?? '';
  if (text && !text.startsWith('{') && !text.startsWith('<')) {
    return (
      <div class="msg msg-assistant msg-streaming" aria-busy="true">
        <RichText text={partial!} />
      </div>
    );
  }
  return (
    <div class="progress" aria-live="polite">
      <span class="progress-text">{progress}</span>
    </div>
  );
}
