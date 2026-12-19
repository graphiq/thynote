import { useEffect, useRef, useState } from 'preact/hooks';
import { confirmation, dismiss, toasts } from '../state/feedback';
import { useFocusTrap } from '../lib/a11y';
import { onEscape } from '../lib/keys';
import { Toggle } from './Controls';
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
  const box = useRef<HTMLDivElement>(null);
  const [option, setOption] = useState(false);
  useFocusTrap(box, !!req);
  useEffect(() => {
    setOption(false);
    if (!req) return;
    okRef.current?.focus();
    return onEscape(() => req.resolve(false, false));
  }, [req]);
  if (!req) return null;
  const body = option && req.option ? req.option.body : req.body;
  return (
    <div class="scrim" onClick={() => req.resolve(false, false)}>
      <div
        ref={box}
        class="dialog"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="dlg-title"
        aria-describedby={body ? 'dlg-body' : undefined}
        onClick={(e) => e.stopPropagation()}>
        <h3 id="dlg-title">{req.title}</h3>
        {body && <p id="dlg-body">{body}</p>}
        {req.option && (
          <div class="dialog-option">
            <span>{req.option.label}</span>
            <Toggle label={req.option.label} on={option} onChange={setOption} />
          </div>
        )}
        <div class="dialog-actions">
          <button class="quiet-btn" onClick={() => req.resolve(false, false)}>
            Cancel
          </button>
          <button ref={okRef} class="quiet-btn" data-accent onClick={() => req.resolve(true, option)}>
            {req.confirm}
          </button>
        </div>
      </div>
    </div>
  );
}
