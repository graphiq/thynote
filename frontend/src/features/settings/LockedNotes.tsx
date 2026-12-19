import { config, saveSettings } from '../../state/settings';
import { askVault, closeVault, vault } from '../../state/vault';
import { Choice } from '../../ui/Controls';
import { Icon } from '../../ui/Icon';

/** The password for locked notes, and when they lock again by themselves. */
export function LockedNotes() {
  const v = vault.value;
  const c = config.value!;
  const many = `${v.locked} locked ${v.locked === 1 ? 'note' : 'notes'}`;
  return (
    <>
      <p class="lede">
        Lock a note from its menu, and everything in it is encrypted on this computer: title, text, history and files. One password opens them all.
      </p>
      {!v.exists ? (
        <Row title="Password" text="You’ll also get a recovery key, in case you forget it." label="Set a password" run={() => void askVault('create')} />
      ) : (
        <>
          <Row
            title={v.open ? 'Unlocked right now' : 'Locked'}
            text={v.locked ? many : 'No note is locked yet.'}
            label={v.open ? 'Lock now' : 'Unlock…'}
            run={() => void (v.open ? closeVault() : askVault('unlock'))}
          />
          <div class="setting">
            <div class="setting-text">
              <span>Lock by itself</span>
              <span class="muted">After this long without using thynote. Closing thynote always locks them.</span>
            </div>
            <Choice
              value={String(c.vaultMinutes)}
              options={[
                { value: '1', label: '1 min' },
                { value: '5', label: '5 min' },
                { value: '10', label: '10 min' },
                { value: '30', label: '30 min' },
                { value: '60', label: '1 hour' },
                { value: '0', label: 'When I close it' },
              ]}
              onChange={(m) => void saveSettings({ vaultMinutes: Number(m) })}
            />
          </div>
          <Row title="Password" text="Changing it is instant, however many notes are locked." label="Change…" run={() => void askVault('change')} />
          <Row title="Recovery key" text="Lost it, or someone saw it? A new one replaces it." label="New key…" run={() => void askVault('renew')} />
          {v.locked > 0 ? (
            <Row title="Forgot the password?" text="Your recovery key lets you choose a new one." label="Use the key…" run={() => void askVault('recover')} />
          ) : (
            <Row title="Start over" text="Nothing is locked, so you can set a new password without the old one." label="New password…" run={() => void askVault('create')} />
          )}
        </>
      )}
      <div class="setting static">
        <div class="setting-text">
          <span>What locking can’t do</span>
          <span class="muted">
            Anyone can still see that a locked note exists, its folder, its icon, when it changed and roughly how long it is. Backups and synced copies
            made before you locked it still have the readable text. And while your notes are unlocked, other programs running on this computer could read them.
          </span>
        </div>
      </div>
    </>
  );
}

function Row({ title, text, label, run }: { title: string; text: string; label: string; run: () => void }) {
  return (
    <div class="setting">
      <div class="setting-text">
        <span>{title}</span>
        <span class="muted">{text}</span>
      </div>
      <button class="quiet-btn" onClick={run}>
        <Icon name="lock" size={15} />
        {label}
      </button>
    </div>
  );
}
