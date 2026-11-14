// Where Ollama runs: this computer, or another machine the user owns (a
// desktop with a bigger GPU, a server over Tailscale, one behind HTTPS).
import { useState } from 'preact/hooks';
import { Local, Settings, message, type app } from '../../lib/api';
import { toast } from '../../state/feedback';
import { config, providers, refreshProviders, saveSettings } from '../../state/settings';
import { Choice } from '../../ui/Controls';
import { Icon } from '../../ui/Icon';

const HERE = 'http://localhost:11434';

export function OllamaServer() {
  const c = config.value;
  const ollama = providers.value.find((p) => p.id === 'ollama');
  const remoteNow = !!ollama?.where && ollama.where !== 'this-computer';
  const [mode, setMode] = useState<'here' | 'remote'>(remoteNow ? 'remote' : 'here');
  const [address, setAddress] = useState(remoteNow ? (c?.ollamaUrl ?? '') : '');
  const [check, setCheck] = useState<app.ServerCheck | null>(null);
  const [busy, setBusy] = useState(false);
  if (!c) return null;

  const switchTo = async (m: 'here' | 'remote') => {
    setMode(m);
    setCheck(null);
    if (m === 'here' && remoteNow) {
      await saveSettings({ ollamaUrl: HERE });
      await refreshProviders();
      toast('Using Ollama on this computer');
    }
  };

  const test = async () => {
    if (!address.trim()) return null;
    setBusy(true);
    try {
      const r = await Local.CheckServer(address);
      setCheck(r);
      return r;
    } finally {
      setBusy(false);
    }
  };

  const use = async () => {
    const r = await test();
    if (!r || !r.url) return; // the address itself is malformed; the error shows
    try {
      await saveSettings({ ollamaUrl: r.url });
      setAddress(r.url);
      await refreshProviders();
      toast(r.reachable ? 'Using your Ollama server' : 'Saved. thynote will use it once it answers.');
    } catch (e) {
      toast(message(e));
    }
  };

  return (
    <>
      <div class="setting">
        <div class="setting-text">
          <span>Where Ollama runs</span>
          <span class="muted">
            On this computer, or on another one of yours with a stronger graphics card. Your notes go only to the machine you choose.
          </span>
        </div>
        <Choice
          value={mode}
          options={[
            { value: 'here', label: 'This computer' },
            { value: 'remote', label: 'Another computer' },
          ]}
          onChange={(v) => void switchTo(v)}
        />
      </div>

      {mode === 'remote' && (
        <div class="server-box">
          <div class="key-field">
            <span class="label">Address {remoteNow && <span class="key-set">· in use</span>}</span>
            <div class="key-row">
              <input
                class="field"
                placeholder="192.168.1.20, my-pc or https://ollama.example.com"
                value={address}
                spellcheck={false}
                aria-label="Ollama server address"
                onInput={(e) => {
                  setAddress(e.currentTarget.value);
                  setCheck(null);
                }}
                onKeyDown={(e) => e.key === 'Enter' && void use()}
              />
              <button class="quiet-btn" disabled={busy || !address.trim()} onClick={() => void test()}>
                Test
              </button>
              <button class="quiet-btn" data-strong disabled={busy || !address.trim()} onClick={() => void use()}>
                Use
              </button>
            </div>
            <CheckResult check={check} busy={busy} />
            <span class="muted key-help">
              Without http:// it uses Ollama's port, 11434. On that computer, start Ollama with OLLAMA_HOST=0.0.0.0 so other devices can
              reach it.
            </span>
          </div>
          <ServerKey saved={!!ollama?.keySaved} onSaved={() => (address.trim() ? void test() : undefined)} />
        </div>
      )}
    </>
  );
}

function CheckResult({ check: r, busy }: { check: app.ServerCheck | null; busy: boolean }) {
  if (busy) return <p class="muted small">Checking…</p>;
  if (!r) return null;
  if (!r.reachable) return <p class="status-error">{r.error}</p>;
  const exposed = r.where === 'internet' && !r.encrypted;
  return (
    <>
      <p class="note-line server-ok">
        <Icon name="check" size={14} />
        <span>
          Ollama {r.version} answered at {r.url}, with {r.models} {r.models === 1 ? 'model' : 'models'}.
          {r.where === 'local-network' && !r.encrypted && ' It travels unencrypted over your local network.'}
          {r.encrypted && ' The connection is encrypted.'}
        </span>
      </p>
      {exposed && (
        <p class="warning">
          <Icon name="lock" size={15} />
          This address is on the internet and the connection isn't encrypted (http), so your notes could be read on the way. Put the server
          behind HTTPS, or reach it through a VPN like Tailscale.
        </p>
      )}
    </>
  );
}

/** An optional key, for a server behind a proxy that asks for one. */
function ServerKey({ saved, onSaved }: { saved: boolean; onSaved: () => void }) {
  const [key, setKey] = useState('');
  const save = async (value: string) => {
    try {
      await Settings.SetKey('ollama', value.trim());
      setKey('');
      await refreshProviders();
      toast(value.trim() ? 'Server key saved to your system keychain' : 'Server key removed');
      onSaved();
    } catch (e) {
      toast(message(e));
    }
  };
  return (
    <div class="key-field">
      <span class="label">Server key, optional {saved && <span class="key-set">· saved</span>}</span>
      <div class="key-row">
        <input
          class="field"
          type="password"
          placeholder={saved ? '••••••••  (replace)' : 'Only if a proxy in front of Ollama asks for one'}
          value={key}
          aria-label="Ollama server key"
          onInput={(e) => setKey(e.currentTarget.value)}
          onKeyDown={(e) => e.key === 'Enter' && key.trim() && void save(key)}
        />
        <button class="quiet-btn" data-strong disabled={!key.trim()} onClick={() => void save(key)}>
          Save
        </button>
        {saved && (
          <button class="quiet-btn" onClick={() => void save('')}>
            Remove
          </button>
        )}
      </div>
      <span class="muted key-help">
        Sent as a bearer token. Stored in your operating system's credential store, never in thynote's database.
      </span>
    </div>
  );
}
