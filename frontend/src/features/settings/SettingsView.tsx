import type { ComponentChildren } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { Search, type search } from '../../lib/api';
import { config, providers, saveSettings } from '../../state/settings';
import { Choice, Stepper, Toggle } from '../../ui/Controls';
import { go, settingsTab, type SettingsTab } from '../../state/ui';
import { Icon } from '../../ui/Icon';
import { Appearance } from './Appearance';
import { OllamaServer } from './OllamaServer';
import { ProviderRow } from './ProviderRow';
import { SettingsResults, SettingsSearchField, settingsQuery } from './SettingsSearch';
import { SmartFeatures } from './SmartFeatures';
import { LockedNotes } from './LockedNotes';
import { SyncSettings } from './SyncSettings';
import { YourData } from './YourData';
import './settings.css';

const TABS: { id: SettingsTab; label: string }[] = [
  { id: 'assistant', label: 'Assistant' },
  { id: 'local', label: 'Local models' },
  { id: 'smart', label: 'Intelligence' },
  { id: 'appearance', label: 'Appearance' },
  { id: 'sync', label: 'Sync' },
  { id: 'locked', label: 'Locked notes' },
  { id: 'data', label: 'Your data' },
  { id: 'general', label: 'General' },
];

export function SettingsView() {
  const c = config.value;
  if (!c) return null;
  const embedders = providers.value.filter((p) => p.embedModel);
  const ollamaWhere = providers.value.find((p) => p.id === 'ollama')?.where;
  const ollamaHere = !ollamaWhere || ollamaWhere === 'this-computer';

  return (
    <div class="view">
      <div class="view-inner">
        <h1>Settings</h1>
        <div class="settings-layout">
          <div class="settings-side">
            <SettingsSearchField />
            <Tabs />
          </div>

          <SettingsResults tabs={TABS} />

          <Panel id="assistant">
            <p class="lede">Choose where your words are processed. Local is private and works offline. Cloud is smarter and faster, but your text leaves this device.</p>

            <div class="providers">
              {providers.value.map((p) => (
                <ProviderRow key={p.id} provider={p} selected={c.chatProvider === p.id} />
              ))}
            </div>

            <h2>Safety limits</h2>
            <div class="setting">
              <div class="setting-text">
                <span>Steps per request</span>
                <span class="muted">How many times the assistant may think and use tools before stopping.</span>
              </div>
              <Stepper value={c.maxSteps} min={1} max={20} onChange={(v) => void saveSettings({ maxSteps: v })} />
            </div>
            <div class="setting">
              <div class="setting-text">
                <span>Time per request</span>
                <span class="muted">After this, the request stops and shows what got done.</span>
              </div>
              <Stepper value={c.timeoutSec} min={10} max={600} step={10} unit="s" onChange={(v) => void saveSettings({ timeoutSec: v })} />
            </div>
            <div class="setting static">
              <div class="setting-text">
                <span>Always asks you first</span>
                <span class="muted">
                  Before deleting anything, and before sending note content to a cloud model. Everything else it changes can be undone from the conversation.
                </span>
              </div>
            </div>
          </Panel>

          <Panel id="local">
            <OllamaServer />
            <div class="setting">
              <div class="setting-text">
                <span>Keep a model in memory</span>
                <span class="muted">After its last use. Longer means faster replies but more memory held.</span>
              </div>
              <Choice
                value={c.keepAlive}
                options={[
                  { value: '1m', label: '1 min' },
                  { value: '5m', label: '5 min' },
                  { value: '30m', label: '30 min' },
                  { value: 'forever', label: 'Until I quit' },
                ]}
                onChange={(v) => void saveSettings({ keepAlive: v })}
              />
            </div>
            {ollamaHere && (
              <div class="setting">
                <div class="setting-text">
                  <span>Run Ollama for me</span>
                  <span class="muted">Start it when needed and stop it when thynote closes. An Ollama you started yourself is never stopped.</span>
                </div>
                <Toggle label="Run Ollama for me" on={c.manageOllama} onChange={(v) => void saveSettings({ manageOllama: v })} />
              </div>
            )}
            <div class="setting">
              <div class="setting-text">
                <span>How much a local model can read at once</span>
                <span class="muted">
                  Its context window. Too small, and long notes or chats get silently cut. Larger uses more GPU memory, so on smaller cards
                  replies get slower (8K was about 15% slower than 4K on an RTX 3060 laptop).
                </span>
              </div>
              <Choice
                value={String(c.localContext)}
                options={[
                  { value: '4096', label: '4K · fastest' },
                  { value: '8192', label: '8K' },
                  { value: '16384', label: '16K · long notes' },
                ]}
                onChange={(v) => void saveSettings({ localContext: Number(v) })}
              />
            </div>
            <div class="setting">
              <div class="setting-text">
                <span>Let reasoning models think first</span>
                <span class="muted">
                  For models like qwen3. Thinking can help with hard questions but makes each reply about ten times slower, and in our tests the
                  assistant did better with it off.
                </span>
              </div>
              <Toggle label="Let reasoning models think first" on={c.localThinking} onChange={(v) => void saveSettings({ localThinking: v })} />
            </div>
            <button class="quiet-btn" data-strong onClick={() => go('models')}>
              <Icon name="download" size={15} />
              Download and manage models
            </button>
          </Panel>

          <Panel id="smart">
            <h2>Semantic search</h2>
            <p class="section-help">Finds notes by meaning, not only exact words. Builds an index of your notes with an embedding model.</p>
            <div class="setting">
              <div class="setting-text">
                <span>Index with</span>
                <IndexStatus />
              </div>
              <Choice
                value={c.embedProvider}
                options={[{ value: 'off', label: 'Off' }, ...embedders.map((p) => ({ value: p.id, label: p.locality === 'local' ? `${p.name} · local` : `${p.name} · cloud` }))]}
                onChange={(v) => {
                  const p = embedders.find((e) => e.id === v);
                  void saveSettings({ embedProvider: v, embedModel: p?.embedModel ?? '' });
                }}
              />
            </div>
            {c.embedProvider !== 'off' && embedders.find((p) => p.id === c.embedProvider)?.locality === 'cloud' && (
              <p class="warning">
                <Icon name="cloud" size={15} /> The full text of every note is sent to {embedders.find((p) => p.id === c.embedProvider)?.name} to build the index, and every search query too.
              </p>
            )}

            <SmartFeatures />
          </Panel>

          <Panel id="appearance">
            <Appearance />
          </Panel>

          <Panel id="sync">
            <SyncSettings />
          </Panel>

          <Panel id="locked">
            <LockedNotes />
          </Panel>

          <Panel id="data">
            <YourData />
          </Panel>

          <Panel id="general">
            <div class="setting">
              <div class="setting-text">
                <span>Day before month</span>
                <span class="muted">Read “03/04” as 3 April when finding task dates.</span>
              </div>
              <Toggle label="Day before month" on={c.dayFirstDates} onChange={(v) => void saveSettings({ dayFirstDates: v })} />
            </div>
            <div class="setting">
              <div class="setting-text">
                <span>Local usage statistics</span>
                <span class="muted">Timings and counts for the Usage view. Stored only on this device, never sent anywhere.</span>
              </div>
              <Toggle label="Local usage statistics" on={c.localMetrics} onChange={(v) => void saveSettings({ localMetrics: v })} />
            </div>
          </Panel>
        </div>
      </div>
    </div>
  );
}

function Tabs() {
  const current = settingsTab.value;
  return (
    <div
      class="settings-tabs"
      role="tablist"
      aria-label="Settings categories"
      aria-orientation="vertical"
      onKeyDown={(e) => {
        const i = TABS.findIndex((t) => t.id === current);
        const to = { ArrowDown: i + 1, ArrowUp: i - 1, ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: TABS.length - 1 }[e.key];
        if (to === undefined) return;
        e.preventDefault();
        const next = (to + TABS.length) % TABS.length;
        settingsTab.value = TABS[next].id;
        (e.currentTarget.children[next] as HTMLElement | undefined)?.focus();
      }}
    >
      {TABS.map((t) => (
        <button
          key={t.id}
          id={`settings-tab-${t.id}`}
          role="tab"
          aria-selected={t.id === current && !settingsQuery.value.trim()}
          aria-controls={`settings-panel-${t.id}`}
          tabIndex={t.id === current ? 0 : -1}
          onClick={() => {
            settingsQuery.value = '';
            settingsTab.value = t.id;
          }}
        >
          {t.label}
        </button>
      ))}
    </div>
  );
}

/** Hidden rather than unmounted, so a running backup or a half-typed pairing code survives a tab switch. */
function Panel({ id, children }: { id: SettingsTab; children: ComponentChildren }) {
  return (
    <div class="settings-panel" role="tabpanel" id={`settings-panel-${id}`} aria-labelledby={`settings-tab-${id}`} hidden={settingsTab.value !== id || !!settingsQuery.value.trim()}>
      {children}
    </div>
  );
}

function IndexStatus() {
  const [s, setS] = useState<search.IndexStatus | null>(null);
  useEffect(() => {
    const tick = () => Search.Status().then(setS);
    void tick();
    const id = window.setInterval(tick, 3000);
    return () => clearInterval(id);
  }, []);
  if (!s || !s.embedder) return <span class="muted">Off: search matches words only.</span>;
  if (s.lastError) return <span class="status-error">Paused: {s.lastError}</span>;
  return (
    <span class="muted">
      {s.notes} notes indexed{s.pending ? `, ${s.pending} waiting` : ''}
    </span>
  );
}
