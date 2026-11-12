import { useEffect, useState } from 'preact/hooks';
import { BrowserOpenURL } from '../../../wailsjs/runtime/runtime';
import { Settings, message, type app } from '../../lib/api';
import { toast } from '../../state/feedback';
import { config, refreshProviders, saveSettings } from '../../state/settings';
import { go } from '../../state/ui';
import { Icon } from '../../ui/Icon';
import { modelInfo, modelTags } from '../../lib/modelInfo';

/** One provider: what it is, where data goes, and (when chosen) its key and model. */
export function ProviderRow({ provider: p, selected }: { provider: app.ProviderInfo; selected: boolean }) {
  const [open, setOpen] = useState(selected);
  const local = p.locality === 'local';

  const choose = () => {
    setOpen(true);
    if (!selected) void saveSettings({ chatProvider: p.id, chatModel: p.defaultModel });
  };

  return (
    <div class="provider" data-selected={selected}>
      <button class="provider-head" onClick={choose} aria-pressed={selected}>
        <span class="provider-radio" />
        <span class="provider-name">{p.name}</span>
        <span class="provider-where">
          <Icon name={local ? 'lock' : 'cloud'} size={14} />
          {local ? 'On this device' : 'Cloud'}
        </span>
        <span class="provider-summary">{p.summary}</span>
      </button>

      {open && (
        <div class="provider-body">
          <dl class="tradeoffs">
            <dt>Where your text goes</dt>
            <dd>{p.dataFlow}</dd>
            <dt>What they keep</dt>
            <dd>{p.retention}</dd>
          </dl>
          <div class="proscons">
            <ul>
              {p.pros.map((x) => (
                <li key={x} class="pro">
                  {x}
                </li>
              ))}
            </ul>
            <ul>
              {p.cons.map((x) => (
                <li key={x} class="con">
                  {x}
                </li>
              ))}
            </ul>
          </div>
          {p.policyUrl && (
            <button class="link" onClick={() => BrowserOpenURL(p.policyUrl!)}>
              Read {p.name}'s terms
            </button>
          )}
          {p.needsKey && <KeyField provider={p} />}
          {selected && <ModelPicker provider={p} />}
        </div>
      )}
    </div>
  );
}

function KeyField({ provider: p }: { provider: app.ProviderInfo }) {
  const [key, setKey] = useState('');
  const save = async () => {
    try {
      await Settings.SetKey(p.id, key.trim());
      setKey('');
      await refreshProviders();
      toast(key.trim() ? 'Key saved to your system keychain' : 'Key removed');
    } catch (e) {
      toast(message(e));
    }
  };
  return (
    <div class="key-field">
      <span class="label">API key {p.hasKey && <span class="key-set">· saved</span>}</span>
      <div class="key-row">
        <input
          class="field"
          type="password"
          placeholder={p.hasKey ? '••••••••  (replace)' : `Paste your free ${p.name} key`}
          value={key}
          onInput={(e) => setKey(e.currentTarget.value)}
          onKeyDown={(e) => e.key === 'Enter' && void save()}
        />
        <button class="quiet-btn" data-strong disabled={!key.trim()} onClick={() => void save()}>
          Save
        </button>
      </div>
      <span class="muted key-help">Stored in your operating system's credential store, never in thynote's database.</span>
    </div>
  );
}

function ModelPicker({ provider: p }: { provider: app.ProviderInfo }) {
  const [models, setModels] = useState<string[] | null>(null);
  const [error, setError] = useState('');
  const current = config.value?.chatModel ?? '';

  useEffect(() => {
    setModels(null);
    setError('');
    Settings.Models(p.id)
      .then((m) => setModels(m ?? []))
      .catch((e) => setError(message(e)));
  }, [p.id, p.hasKey]);

  return (
    <div class="model-picker">
      <span class="label">Model</span>
      {error && <p class="status-error">{error}</p>}
      {error && local(p) && (
        <button class="quiet-btn" data-strong onClick={() => go('models')}>
          Open local models
        </button>
      )}
      {!error && !models && <p class="muted">Checking what's available…</p>}
      {models && models.length === 0 && local(p) && (
        <p class="muted">No models installed. Run “ollama pull {p.defaultModel}” in a terminal.</p>
      )}
      {models && models.length > 0 && (
        <div class="model-chips">
          {models.slice(0, 24).map((m) => (
            <button
              key={m}
              class="model-chip"
              aria-pressed={m === current}
              title={modelInfo(m)?.languages}
              onClick={() => void saveSettings({ chatModel: m })}
            >
              {m}
              {modelTags(m).map((t) => (
                <span key={t} class="model-tag" data-warn={t === 'no tools'}>
                  {t}
                </span>
              ))}
            </button>
          ))}
        </div>
      )}
      {current && modelInfo(current) && (
        <p class="note-line model-about">
          <strong>{current}</strong>: {modelInfo(current)!.languages}
          {modelInfo(current)!.tools === false ? ' · can chat, but can’t use tools (searching or changing notes)' : modelInfo(current)!.tools ? ' · uses tools' : ''}
        </p>
      )}
    </div>
  );
}

const local = (p: app.ProviderInfo) => p.locality === 'local';
