// Everything that asks for the locked notes' password: setting it, unlocking,
// changing it, and the recovery key, which is shown once.
import { useEffect, useRef, useState } from 'preact/hooks';
import { Vault, message } from '../../lib/api';
import { useFocusTrap } from '../../lib/a11y';
import { focusOnMount } from '../../lib/focus';
import { onEscape } from '../../lib/keys';
import { ASSISTANT } from '../../lib/assistant';
import { toast } from '../../state/feedback';
import { askVault, vaultDialog, type VaultStep } from '../../state/vault';
import { Icon } from '../../ui/Icon';
import './vault.css';

const copy: Record<VaultStep, { title: string; text: string; go: string }> = {
  create: {
    title: 'Set a password for locked notes',
    text: `One password for all of them. Everything in a locked note is encrypted: title, text, history and files. ${ASSISTANT}, search and sync can’t see it.`,
    go: 'Set password',
  },
  unlock: { title: 'Unlock your locked notes', text: '', go: 'Unlock' },
  recover: { title: 'Use your recovery key', text: 'Then choose a new password.', go: 'Set new password' },
  change: { title: 'Change the password', text: 'Your recovery key stays the same.', go: 'Change password' },
  renew: { title: 'Get a new recovery key', text: 'The old one stops working.', go: 'Continue' },
};

export function VaultDialog() {
  const req = vaultDialog.value;
  return req ? <Dialog key={req.step} step={req.step} done={req.resolve} /> : null;
}

function Dialog({ step, done }: { step: VaultStep; done: (ok: boolean) => void }) {
  const box = useRef<HTMLDivElement>(null);
  const [old, setOld] = useState(''); // the current password, or the recovery key
  const [next, setNext] = useState('');
  const [again, setAgain] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [recovery, setRecovery] = useState('');
  useFocusTrap(box, true);
  // Once a recovery key is on screen, only its own button closes the dialog.
  const cancel = () => !busy && !recovery && done(false);
  useEffect(() => onEscape(cancel), [busy, recovery]);

  const setsPassword = step === 'create' || step === 'recover' || step === 'change';
  const asksOld = step !== 'create';

  const submit = async (e: Event) => {
    e.preventDefault();
    if (setsPassword && [...next].length < 8) return setError('Use at least 8 characters.');
    if (setsPassword && next !== again) return setError('The two passwords are different.');
    setError('');
    setBusy(true);
    try {
      if (step === 'create') return setRecovery(await Vault.Create(next));
      if (step === 'renew') return setRecovery(await Vault.NewRecoveryKey(old));
      if (step === 'unlock') await Vault.Unlock(old);
      if (step === 'recover') await Vault.Recover(old, next);
      if (step === 'change') {
        await Vault.ChangePassword(old, next);
        toast('Password changed');
      }
      done(true);
    } catch (err) {
      const m = message(err);
      setError(m.charAt(0).toUpperCase() + m.slice(1) + '.');
    } finally {
      setBusy(false);
    }
  };

  const t = copy[step];
  return (
    <div class="scrim" onMouseDown={(e) => e.target === e.currentTarget && cancel()}>
      <div ref={box} class="dialog vault-dialog" role="dialog" aria-modal="true" aria-labelledby="vault-title">
        {recovery ? (
          <RecoveryKey value={recovery} onSaved={() => done(true)} />
        ) : (
          <form onSubmit={(e) => void submit(e)}>
            <h3 id="vault-title">{t.title}</h3>
            {t.text && <p>{t.text}</p>}
            {asksOld &&
              (step === 'recover' ? (
                <input ref={focusOnMount} class="field vault-key-input" aria-label="Recovery key" placeholder="Recovery key" autocomplete="off" spellcheck={false} value={old} onInput={(e) => setOld(e.currentTarget.value)} />
              ) : (
                <Password label={step === 'change' ? 'Current password' : 'Password'} value={old} onInput={setOld} first />
              ))}
            {setsPassword && (
              <>
                <Password label={step === 'create' ? 'Password' : 'New password'} value={next} onInput={setNext} first={!asksOld} />
                <Password label="The same again" value={again} onInput={setAgain} />
              </>
            )}
            {error && (
              <p class="status-error" role="alert">
                {error}
              </p>
            )}
            <div class="dialog-actions">
              {step === 'unlock' && (
                <button type="button" class="quiet-btn vault-forgot" onClick={() => forgot(done)}>
                  Forgot it?
                </button>
              )}
              <button type="button" class="quiet-btn" disabled={busy} onClick={cancel}>
                Cancel
              </button>
              <button type="submit" class="quiet-btn" data-accent aria-busy={busy} disabled={busy || (asksOld && !old) || (setsPassword && (!next || !again))}>
                {busy ? 'Working…' : t.go}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}

/** On to the recovery key; whoever was waiting for the password gets that outcome. */
async function forgot(done: (ok: boolean) => void) {
  vaultDialog.value = null;
  done(await askVault('recover'));
}

function RecoveryKey({ value, onSaved }: { value: string; onSaved: () => void }) {
  const [copied, setCopied] = useState(false);
  return (
    <>
      <h3 id="vault-title">Write down your recovery key</h3>
      <p>
        It opens your locked notes if you forget the password. It’s shown only now and stored nowhere. Without the password and this key, your
        locked notes are gone for good: nobody can open them, us included.
      </p>
      <p class="vault-key" aria-label="Recovery key">
        {value}
      </p>
      <div class="dialog-actions">
        <button
          class="quiet-btn"
          onClick={() =>
            void navigator.clipboard.writeText(value).then(
              () => setCopied(true),
              () => toast('Couldn’t copy it. Select it and copy it by hand.'),
            )
          }
        >
          {copied ? 'Copied' : 'Copy'}
        </button>
        <button ref={focusOnMount} class="quiet-btn" data-accent onClick={onSaved}>
          <Icon name="check" size={15} />
          I’ve saved it
        </button>
      </div>
    </>
  );
}

export function Password({ label, value, onInput, first }: { label: string; value: string; onInput: (v: string) => void; first?: boolean }) {
  return (
    <input
      ref={first ? focusOnMount : undefined}
      class="field"
      type="password"
      aria-label={label}
      placeholder={label}
      autocomplete="off"
      value={value}
      onInput={(e) => onInput(e.currentTarget.value)}
    />
  );
}
