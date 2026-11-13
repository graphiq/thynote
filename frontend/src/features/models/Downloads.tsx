import { useEffect, useState } from 'preact/hooks';
import { Local, type localai } from '../../lib/api';
import { bytes } from '../../lib/format';
import { downloads, startDownload, type Progress } from '../../state/localai';
import { Icon } from '../../ui/Icon';
import { modelInfo } from '../../lib/modelInfo';
import { FitTag } from './Computer';

export function Downloads({ installed }: { installed: localai.Model[] }) {
  const [catalog, setCatalog] = useState<localai.Suggestion[]>([]);
  const [name, setName] = useState('');
  useEffect(() => {
    Local.Catalog().then((c) => setCatalog(c ?? []));
  }, []);

  const have = new Set(installed.map((m) => m.name));
  const active = downloads.value;
  const pull = (model: string) => {
    if (!model.trim()) return;
    startDownload(model.trim());
    void Local.Pull(model.trim());
  };

  return (
    <section>
      <h2>Download</h2>
      {Object.values(active).map((p) => (
        <DownloadRow key={p.model} p={p} />
      ))}
      <ul class="rows">
        {catalog
          .filter((s) => !have.has(s.name) && !active[s.name])
          .map((s) => (
            <li key={s.name} class="row catalog-row" title={modelInfo(s.name)?.detail}>
              <span class="row-main">
                {s.name}
                <span class="catalog-note">{s.note}</span>
              </span>
              {s.use !== 'embed' && <FitTag name={s.name} />}
              {modelInfo(s.name)?.multilingual && s.use !== 'embed' && <span class="tag">multilingual</span>}
              <span class="tag">{s.use === 'embed' ? 'search' : s.tools ? 'assistant' : 'chat only'}</span>
              <span class="muted">{s.size}</span>
              <button class="icon-btn" title={`Download ${s.name}`} onClick={() => pull(s.name)}>
                <Icon name="download" size={16} />
              </button>
            </li>
          ))}
      </ul>
      <div class="pull-any">
        <input
          class="field"
          placeholder="Any model from ollama.com/library, e.g. phi4-mini"
          value={name}
          onInput={(e) => setName(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              pull(name);
              setName('');
            }
          }}
        />
        <button
          class="quiet-btn"
          data-strong
          disabled={!name.trim()}
          onClick={() => {
            pull(name);
            setName('');
          }}
        >
          Download
        </button>
      </div>
    </section>
  );
}

function DownloadRow({ p }: { p: Progress }) {
  const pct = p.total ? Math.min(100, (p.completed / p.total) * 100) : 0;
  return (
    <div class="download">
      <div class="download-head">
        <span class="row-main">{p.model}</span>
        <span class="muted">{p.total ? `${bytes(p.completed)} of ${bytes(p.total)}` : p.status}</span>
        <button class="quiet-btn" onClick={() => void Local.CancelPull(p.model)}>
          Cancel
        </button>
      </div>
      <div class="progress-track">
        <div class="progress-fill" style={{ transform: `scaleX(${pct / 100})` }} />
      </div>
    </div>
  );
}
