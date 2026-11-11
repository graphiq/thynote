import { useEffect, useRef, useState } from 'preact/hooks';
import { useSignalEffect } from '@preact/signals';
import { approvals, ask, cancel, clear, messages, running } from '../../state/agent';
import { chatProfile, config } from '../../state/settings';
import { agentOpen, go } from '../../state/ui';
import { Icon } from '../../ui/Icon';
import { ApprovalCard } from './ApprovalCard';
import { MessageView } from './MessageView';
import './agent.css';

export function AgentPane() {
  const open = agentOpen.value;
  return (
    <aside class="agent-pane" data-open={open} aria-hidden={!open}>
      {open && <PaneBody />}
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

      <div class="pane-scroll" ref={scroller}>
        {empty && <EmptyState />}
        {messages.value.map((m) => (
          <MessageView key={m.id} message={m} />
        ))}
        {approvals.value.map((a) => (
          <ApprovalCard key={a.id} approval={a} />
        ))}
        {running.value && approvals.value.length === 0 && (
          <div class="progress">
            <span class="progress-text">{running.value.progress}</span>
          </div>
        )}
      </div>

      <Composer />
    </div>
  );
}

function ModelBadge() {
  const p = chatProfile.value;
  const model = config.value?.chatModel;
  if (!p) return <span />;
  const local = p.locality === 'local';
  return (
    <button class="model-badge" onClick={() => go('settings')} title="Change model">
      <Icon name={local ? 'lock' : 'cloud'} size={15} />
      <span class="model-name">{model}</span>
      <span class="model-where">{local ? 'on this device' : `${p.name} cloud`}</span>
    </button>
  );
}

const suggestions = [
  'What did I write about this week?',
  'What tasks are due soon?',
  'Summarise my notes from today',
];

function EmptyState() {
  return (
    <div class="pane-empty stagger">
      <p class="pane-empty-title">Ask about your notes</p>
      <p class="muted">It can search, read, file and create notes and tasks. Anything it changes can be undone.</p>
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

function Composer() {
  const [text, setText] = useState('');
  const ref = useRef<HTMLTextAreaElement>(null);
  const busy = !!running.value;
  const p = chatProfile.value;

  useEffect(() => {
    ref.current?.focus();
  }, []);

  const send = () => {
    if (!text.trim() || busy) return;
    void ask(text);
    setText('');
  };

  return (
    <div class="composer">
      <div class="composer-box">
        <textarea
          ref={ref}
          rows={1}
          placeholder="Ask anything"
          value={text}
          onInput={(e) => setText(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault();
              send();
            }
          }}
        />
        {busy ? (
          <button class="send" title="Stop" onClick={cancel}>
            <Icon name="stop" size={16} />
          </button>
        ) : (
          <button class="send" title="Send" disabled={!text.trim()} onClick={send}>
            <Icon name="arrowUp" size={16} />
          </button>
        )}
      </div>
      {p && (
        <p class="disclosure">
          {p.locality === 'local'
            ? 'Everything stays on this device.'
            : `Your messages go to ${p.name}. Note content is shared only when you approve it.`}
        </p>
      )}
    </div>
  );
}
