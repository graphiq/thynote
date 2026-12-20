// In place of a locked note until its password is given.
import { useState } from 'preact/hooks';
import { Vault, message } from '../../lib/api';
import { focused } from '../../state/split';
import { askVault } from '../../state/vault';
import { Icon } from '../../ui/Icon';
import { usePane } from '../editor/pane';
import { Password } from './VaultDialog';
import './vault.css';

export function LockScreen() {
  const here = focused.peek() === usePane(); // notes can lock by themselves while you write in another pane
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const unlock = async (e: Event) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await Vault.Unlock(password); // the note then shows itself (state/vault.ts)
      setPassword('');
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div class="lock-screen">
      <form class="lock-form" onSubmit={(e) => void unlock(e)}>
        <Icon name="lock" size={40} />
        <h1>This note is locked</h1>
        <div class="lock-row">
          <Password label="Password" value={password} onInput={setPassword} first={here} />
          <button class="quiet-btn" data-accent type="submit" aria-busy={busy} disabled={busy || !password}>
            {busy ? 'Unlocking…' : 'Unlock'}
          </button>
        </div>
        <p class={error ? 'status-error' : 'muted'} role={error ? 'alert' : undefined}>
          {error ? error.charAt(0).toUpperCase() + error.slice(1) + '.' : 'This opens all your locked notes.'}
        </p>
        <button type="button" class="quiet-btn" onClick={() => void askVault('recover')}>
          Forgot it?
        </button>
      </form>
    </div>
  );
}
