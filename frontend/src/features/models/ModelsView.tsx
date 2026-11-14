import { useEffect, useState } from 'preact/hooks';
import { BrowserOpenURL } from '../../../wailsjs/runtime/runtime';
import { Local, message, type localai } from '../../lib/api';
import { bytes } from '../../lib/format';
import { toast } from '../../state/feedback';
import { installedVersion } from '../../state/localai';
import { ComputerSection } from './Computer';
import { Downloads } from './Downloads';
import { InMemory } from './InMemory';
import { Installed } from './Installed';
import './models.css';
import { Icon } from '../../ui/Icon';

/** Local models: is Ollama up, what's in memory, what's on disk, what to get. */
export function ModelsView() {
  const [status, setStatus] = useState<localai.Status | null>(null);
  const [installed, setInstalled] = useState<localai.Model[]>([]);

  const refreshStatus = () => Local.Status().then(setStatus);
  useEffect(() => {
    void refreshStatus();
    const id = window.setInterval(refreshStatus, 3000);
    return () => clearInterval(id);
  }, []);

  const up = !!status?.reachable;
  const v = installedVersion.value;
  useEffect(() => {
    if (up) Local.Installed().then((m) => setInstalled(m ?? [])).catch(() => setInstalled([]));
  }, [up, v]);

  return (
    <div class="view">
      <div class="view-inner">
        <h1>Local models</h1>
        <p class="lede">
          {status?.remote
            ? `Models on your Ollama server at ${status.host}. Downloads, deletions and memory are that machine's.`
            : 'Models that run on this computer through Ollama. Nothing you write leaves the device.'}
        </p>

        <StatusLine status={status} onChange={refreshStatus} />
        <ComputerSection />

        {up && (
          <>
            <InMemory />
            <Installed models={installed} />
            <Downloads installed={installed} />
            <p class="muted small disk">{bytes(installed.reduce((n, m) => n + m.size, 0))} used on disk by models.</p>
          </>
        )}
      </div>
    </div>
  );
}

function StatusLine({ status: s, onChange }: { status: localai.Status | null; onChange: () => void }) {
  const [busy, setBusy] = useState(false);
  if (!s) return null;

  const act = async (fn: () => Promise<void>) => {
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      toast(message(e));
    } finally {
      setBusy(false);
      onChange();
    }
  };

  if (s.remote && !s.reachable) {
    return (
      <div class="ollama-status">
        <span>
          Can't reach your Ollama server at {s.host}.
          <span class="muted"> Check that it's on and that Ollama there was started with OLLAMA_HOST=0.0.0.0, or change it in Settings.</span>
        </span>
      </div>
    );
  }
  if (s.remote) {
    return (
      <div class="ollama-status" data-up="true">
        <Icon name="server" size={16} />
        <span>
          Ollama {s.version} is running on {s.host}
          <span class="muted"> · your server</span>
        </span>
      </div>
    );
  }
  if (!s.binary && !s.reachable) {
    return (
      <div class="ollama-status">
        <span>Ollama isn't installed.</span>
        <button class="quiet-btn" data-accent onClick={() => BrowserOpenURL('https://ollama.com/download')}>
          Get Ollama
        </button>
      </div>
    );
  }
  if (!s.reachable) {
    return (
      <div class="ollama-status">
        <span>{s.starting || busy ? 'Starting Ollama…' : 'Ollama is installed but not running.'}</span>
        <button class="quiet-btn" data-accent disabled={s.starting || busy} onClick={() => act(() => Local.Start())}>
          Start
        </button>
      </div>
    );
  }
  return (
    <div class="ollama-status" data-up="true">
      <Icon name="cpu" size={16} />
      <span>
        Ollama {s.version} is running
        <span class="muted">{s.startedByUs ? ' · started by thynote, stops when you close it' : ' · started outside thynote, left running on exit'}</span>
      </span>
      {s.startedByUs && (
        <button class="quiet-btn" disabled={busy} onClick={() => act(() => Local.Stop())}>
          Stop
        </button>
      )}
    </div>
  );
}
