import { useEffect, useState } from 'preact/hooks';
import { Sync, message, on, type syncer } from '../../lib/api';
import { ago } from '../../lib/time';
import { confirm, toast } from '../../state/feedback';
import { Icon } from '../../ui/Icon';

type Panel = 'none' | 'join';

/** Sync between the user's own computers: no account, no server. */
export function SyncSettings() {
  const [status, setStatus] = useState<syncer.Status | null>(null);
  const [panel, setPanel] = useState<Panel>('none');

  useEffect(() => {
    void Sync.Status().then(setStatus).catch(() => {});
    return on<syncer.Status>('sync:status', setStatus);
  }, []);

  const act = async (fn: () => Promise<unknown>) => {
    try {
      await fn();
    } catch (e) {
      toast(message(e));
    }
    void Sync.Status().then(setStatus).catch(() => {});
  };

  const pairing = status?.pairing;
  const peers = status?.peers ?? [];
  const drive = status?.drive;

  const remove = async (p: syncer.PeerStatus) => {
    const ok = await confirm(
      `Stop syncing with ${p.name}?`,
      'Remove',
      'Its notes stay on that computer, but the two will no longer sync. To sync again, pair them with a new code.',
    );
    if (ok) await act(() => Sync.RemovePeer(p.id));
  };

  const forgetDrive = async () => {
    const ok = await confirm('Stop using this drive?', 'Stop using it', 'What is already on the drive stays there, encrypted.');
    if (ok) await act(() => Sync.ForgetDrive());
  };

  return (
    <>
      <p class="muted sync-intro">Keep your notes the same on your own computers, directly over your network or with a USB drive. No account, and nothing goes through a server.</p>

      {peers.map((p) => (
        <div class="setting" key={p.id}>
          <div class="setting-text">
            <span class="sync-peer">
              <i class="sync-dot" data-on={p.online} aria-hidden="true" />
              {p.name}
            </span>
            <span class="muted">
              {p.online ? 'On this network' : 'Not nearby'}
              {p.lastSync ? ` · synced ${ago(p.lastSync)}` : ' · not synced yet'}
            </span>
          </div>
          <button class="quiet-btn" onClick={() => void remove(p)}>
            Remove
          </button>
        </div>
      ))}

      {pairing ? (
        <PairPanel info={pairing} onCancel={() => void act(() => Sync.CancelPairing())} />
      ) : panel === 'join' ? (
        <JoinPanel
          onDone={(name) => {
            setPanel('none');
            toast(`Paired with ${name}. Syncing now.`);
            void Sync.Status().then(setStatus);
          }}
          onCancel={() => setPanel('none')}
        />
      ) : (
        <div class="setting">
          <div class="setting-text">
            <span>{peers.length ? 'Add another computer' : 'Add a computer'}</span>
            <span class="muted">Show a code here and type it on the other computer, or the other way round.</span>
          </div>
          <div class="sync-actions">
            <button class="quiet-btn" onClick={() => void act(() => Sync.StartPairing())}>
              Show a code
            </button>
            <button class="quiet-btn" onClick={() => setPanel('join')}>
              Enter a code
            </button>
          </div>
        </div>
      )}

      <div class="setting">
        <div class="setting-text">
          <span>USB drive or folder</span>
          <span class="muted">
            {drive
              ? `${drive.path} · ${drive.present ? 'connected' : 'not plugged in'}${drive.lastSync ? ` · synced ${ago(drive.lastSync)}` : ''}`
              : 'For computers that aren’t on the same network. Pair them once first; everything on the drive is encrypted.'}
          </span>
        </div>
        {drive ? (
          <button class="quiet-btn" onClick={() => void forgetDrive()}>
            Stop using it
          </button>
        ) : (
          <button class="quiet-btn" disabled={peers.length === 0} title={peers.length ? undefined : 'Pair a computer first'} onClick={() => void act(() => Sync.ChooseDrive())}>
            <Icon name="folderPlus" size={15} />
            Choose…
          </button>
        )}
      </div>

      {(peers.length > 0 || drive) && (
        <div class="setting">
          <div class="setting-text">
            <span>{status?.syncing ? 'Syncing…' : 'Syncs by itself'}</span>
            <span class="muted">If two computers edit the same note, the newest edit wins and the other is kept in its version history.</span>
          </div>
          <button class="quiet-btn" disabled={status?.syncing} onClick={() => void act(() => Sync.SyncNow())}>
            Sync now
          </button>
        </div>
      )}

      {status?.error && (
        <p class="warning" role="status">
          <Icon name="close" size={15} /> {status.error}
        </p>
      )}
    </>
  );
}

function PairPanel({ info, onCancel }: { info: syncer.PairInfo; onCancel: () => void }) {
  return (
    <div class="sync-panel" role="status">
      <p class="muted">On the other computer, open Settings › Sync, choose Enter a code, and type:</p>
      <p class="sync-code">{info.code}</p>
      {info.addresses.length > 0 && (
        <p class="muted sync-small">
          If it can’t find this computer, also type its address: {info.addresses.join(' or ')}
        </p>
      )}
      <p class="muted sync-small">Your system may ask to allow thynote on your network. The code works for 5 minutes.</p>
      <div class="sync-actions">
        <button class="quiet-btn" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </div>
  );
}

function JoinPanel({ onDone, onCancel }: { onDone: (name: string) => void; onCancel: () => void }) {
  const [code, setCode] = useState('');
  const [address, setAddress] = useState('');
  const [busy, setBusy] = useState(false);

  const join = async () => {
    setBusy(true);
    try {
      onDone(await Sync.Join(code, address));
    } catch (e) {
      toast(message(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      class="sync-panel"
      onSubmit={(e) => {
        e.preventDefault();
        void join();
      }}
    >
      <p class="muted">Type the code shown on your other computer.</p>
      <input
        class="field sync-code-input"
        placeholder="XXXXX-XXXXX"
        aria-label="Pairing code"
        autocomplete="off"
        spellcheck={false}
        value={code}
        onInput={(e) => setCode(e.currentTarget.value)}
      />
      <input
        class="field"
        placeholder="Its address, only if it can’t be found"
        aria-label="The other computer's address (optional)"
        autocomplete="off"
        spellcheck={false}
        value={address}
        onInput={(e) => setAddress(e.currentTarget.value)}
      />
      <div class="sync-actions">
        <button type="button" class="quiet-btn" onClick={onCancel}>
          Cancel
        </button>
        <button type="submit" class="quiet-btn" data-accent disabled={busy || code.trim().length < 10}>
          {busy ? 'Looking for it…' : 'Pair'}
        </button>
      </div>
    </form>
  );
}
