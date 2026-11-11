import { useEffect, useState } from 'preact/hooks';
import { Local, message, type localai } from '../../lib/api';
import { bytes, until } from '../../lib/format';
import { toast } from '../../state/feedback';

const POLL_MS = 2000;

/** Live view of what Ollama holds in memory right now. */
export function InMemory() {
  const [loaded, setLoaded] = useState<localai.Loaded[]>([]);
  const refresh = () => Local.Running().then((r) => setLoaded(r ?? [])).catch(() => setLoaded([]));

  useEffect(() => {
    void refresh();
    const id = window.setInterval(refresh, POLL_MS);
    return () => clearInterval(id);
  }, []);

  const unload = async (name: string) => {
    try {
      await Local.Unload(name);
      void refresh();
    } catch (e) {
      toast(message(e));
    }
  };

  const total = loaded.reduce((n, m) => n + m.size, 0);
  return (
    <section>
      <h2>
        In memory <span class="muted h2-aside">{loaded.length ? bytes(total) : 'nothing loaded'}</span>
      </h2>
      {loaded.length === 0 && <p class="muted small">Models load on first use and unload after the keep-alive time you set in Settings.</p>}
      <ul class="rows">
        {loaded.map((m) => {
          const gpu = m.size ? Math.round((m.sizeVram / m.size) * 100) : 0;
          const left = until(m.expiresAt);
          return (
            <li key={m.name} class="row">
              <span class="live-dot" />
              <span class="row-main">{m.name}</span>
              <span class="muted">{bytes(m.size)}</span>
              <span class="muted">{gpu > 0 ? `${gpu}% GPU` : 'CPU'}</span>
              <span class="muted">{left ? `unloads in ${left}` : 'kept loaded'}</span>
              <button class="quiet-btn" onClick={() => void unload(m.name)}>
                Unload
              </button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
