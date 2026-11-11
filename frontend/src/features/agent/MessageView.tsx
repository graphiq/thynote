import { useState } from 'preact/hooks';
import { undo, undone, type ChatMessage } from '../../state/agent';
import { Icon } from '../../ui/Icon';
import { RichText } from './RichText';
import { Trace } from './Trace';

const statusNote: Record<string, string> = {
  step_limit: 'Stopped at the step limit',
  timeout: 'Stopped at the time limit',
  failed: 'Couldn’t finish',
};

export function MessageView({ message: m }: { message: ChatMessage }) {
  const [why, setWhy] = useState(false);
  if (m.role === 'user') {
    return <div class="msg msg-user">{m.text}</div>;
  }
  const note = m.status ? statusNote[m.status] : undefined;
  return (
    <div class="msg msg-assistant">
      {m.text && <RichText text={m.text} />}
      {(note || m.hint) && (
        <div class="msg-notice">
          {note && <strong>{note}. </strong>}
          {m.hint}
        </div>
      )}
      {m.actions && m.actions.length > 0 && (
        <ul class="msg-actions">
          {m.actions.map((a) => {
            const isUndone = undone.value.has(a.id);
            return (
              <li key={a.id} data-undone={isUndone}>
                <Icon name="check" size={14} />
                <span>{a.summary}</span>
                {a.canUndo && !isUndone && (
                  <button class="msg-undo" onClick={() => void undo(a.id)}>
                    Undo
                  </button>
                )}
                {isUndone && <span class="muted">Undone</span>}
              </li>
            );
          })}
        </ul>
      )}
      {m.runId && (
        <button class="msg-why" onClick={() => setWhy(!why)}>
          {why ? 'Hide details' : 'Why? What was sent?'}
        </button>
      )}
      {why && m.runId && <Trace runId={m.runId} />}
    </div>
  );
}
