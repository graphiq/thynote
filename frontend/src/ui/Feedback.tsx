import { useEffect, useRef } from 'preact/hooks';
import { confirmation, dismiss, toasts } from '../state/feedback';
import { onEscape } from '../lib/keys';
import { Icon } from './Icon';
import './feedback.css';

export function Toasts() {
  return (
    <div class="toasts" role="status" aria-live="polite">
      {toasts.value.map((t) => (
        <div key={t.id} class="toast" data-tone={t.tone}>
          {t.icon && <Icon name={t.icon} size={15} />}
          <span>{t.text}</span>
          {t.action && (
            <button
              class="toast-action"
              onClick={() => {
                t.action!.run();
                dismiss(t.id);
              }}
            >
              {t.action.label}
            </button>
          )}
        </div>
      ))}
    </div>
  );
}

/** In-app confirmation, replacing window.confirm. */
export function ConfirmDialog() {
  const req = confirmation.value;
  const okRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!req) return;
    okRef.current?.focus();
    return onEscape(() => req.resolve(false));
  }, [req]);
  if (!req) return null;
  return (
    <div class="scrim" onClick={() => req.resolve(false)}>
      <div class="dialog" role="alertdialog" aria-labelledby="dlg-title" onClick={(e) => e.stopPropagation()}>
        <h3 id="dlg-title">{req.title}</h3>
        {req.body && <p>{req.body}</p>}
        <div class="dialog-actions">
          <button class="quiet-btn" onClick={() => req.resolve(false)}>
            Cancel
          </button>
          <button ref={okRef} class="quiet-btn" data-accent onClick={() => req.resolve(true)}>
            {req.confirm}
          </button>
        </div>
      </div>
    </div>
  );
}
