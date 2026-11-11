import { useEffect, useState } from 'preact/hooks';
import { Settings, Tasks, message, type app } from '../../lib/api';
import { chatProfile, config, saveSettings } from '../../state/settings';
import { go } from '../../state/ui';
import { Choice, Toggle } from '../../ui/Controls';
import { Icon } from '../../ui/Icon';

/** The AI features beyond the assistant, each with its trade-off spelled out. */
export function SmartFeatures() {
  const c = config.value;
  const assistant = chatProfile.value;
  if (!c) return null;
  const cloud = assistant?.locality === 'cloud';
  const assistantLabel = `Assistant's model${assistant ? ` · ${assistant.name}` : ''}`;
  const usesLocal = c.selectionModel === 'local' || c.smartTasks === 'local';

  return (
    <>
      <h2>Smart features</h2>
      <p class="section-help">Each one says what it costs and where your text goes. Change any of them at any time.</p>

      <div class="setting">
        <div class="setting-text">
          <span>Suggest folders from what a note is about</span>
          <span class="muted">Compares an unfiled note with your folders using the search index. On this device, no tokens.</span>
          {c.suggestFolders && c.embedProvider === 'off' && <span class="muted">Needs semantic search (above) to be on.</span>}
        </div>
        <Toggle label="Suggest folders" on={c.suggestFolders} onChange={(v) => void saveSettings({ suggestFolders: v })} />
      </div>

      <div class="setting">
        <div class="setting-text">
          <span>Ask about a selection</span>
          <span class="muted">
            Select text, then Ask. Sends only the selection and your request, once per click: about 300 tokens for a paragraph.
          </span>
        </div>
        <Choice
          value={c.selectionModel}
          options={[
            { value: 'assistant', label: assistantLabel },
            { value: 'local', label: 'This device' },
          ]}
          onChange={(v) => void saveSettings({ selectionModel: v })}
        />
      </div>
      {c.selectionModel === 'assistant' && cloud && (
        <p class="note-line">
          <Icon name="cloud" size={14} /> Selections you ask about go to {assistant?.name}.
        </p>
      )}

      <div class="setting">
        <div class="setting-text">
          <span>Smarter task extraction</span>
          <span class="muted">
            After you pause on a note, a model also reads its new lines to catch loosely worded tasks. Suggestions are marked and can be dismissed;
            your notes are never changed.
          </span>
        </div>
        <Choice
          value={c.smartTasks}
          options={[
            { value: 'off', label: 'Off' },
            { value: 'local', label: 'This device' },
            { value: 'assistant', label: assistantLabel },
          ]}
          onChange={(v) => void saveSettings({ smartTasks: v })}
        />
      </div>
      {c.smartTasks === 'assistant' && cloud && (
        <p class="warning">
          <Icon name="cloud" size={15} /> New lines of every note you edit are sent to {assistant?.name}, about 500 tokens per check. Only lines it hasn't
          read before are sent.
        </p>
      )}
      {c.smartTasks === 'local' && <p class="note-line">Free and private; runs on your computer, a little slower.</p>}
      {c.smartTasks !== 'off' && <SmartStatusLine />}

      {usesLocal && <LocalModelPicker current={c.localModel} />}
    </>
  );
}

/** What smarter extraction did this session, so its cost stays visible. */
function SmartStatusLine() {
  const [s, setS] = useState<app.SmartStatus | null>(null);
  useEffect(() => {
    const load = () => Tasks.SmartStatus().then(setS).catch(() => {});
    void load();
    const t = window.setInterval(load, 5000);
    return () => clearInterval(t);
  }, []);
  if (!s || !s.lastRun) return <p class="note-line">Runs 10 seconds after you stop typing in a note.</p>;
  if (s.lastError) return <p class="note-line status-error">Last check failed: {s.lastError}</p>;
  return (
    <p class="note-line">
      This session: {s.checks} {s.checks === 1 ? 'check' : 'checks'} · {s.found} {s.found === 1 ? 'task' : 'tasks'} suggested ·{' '}
      {(s.tokensIn + s.tokensOut).toLocaleString()} tokens
    </p>
  );
}

/** Which installed Ollama model the "This device" options use. */
function LocalModelPicker({ current }: { current: string }) {
  const [models, setModels] = useState<string[] | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    Settings.Models('ollama')
      .then((m) => setModels(m ?? []))
      .catch((e) => setError(message(e)));
  }, []);
  return (
    <div class="setting setting-stack">
      <div class="setting-text">
        <span>Model for on-device features</span>
        <span class="muted">Bigger models understand more; smaller ones answer faster.</span>
      </div>
      {error && (
        <p class="note-line">
          Ollama isn't reachable.{' '}
          <button class="link" onClick={() => go('models')}>
            Open local models
          </button>
        </p>
      )}
      {models && models.length === 0 && (
        <p class="note-line">
          No local models installed yet.{' '}
          <button class="link" onClick={() => go('models')}>
            Download one
          </button>
        </p>
      )}
      {models && models.length > 0 && (
        <div class="model-chips">
          {models
            .filter((m) => !/embed/i.test(m)) // embedding models can't answer questions
            .map((m) => (
              <button key={m} class="model-chip" aria-pressed={m === current || m === `${current}:latest`} onClick={() => void saveSettings({ localModel: m })}>
                {m}
              </button>
            ))}
        </div>
      )}
    </div>
  );
}
