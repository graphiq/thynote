import { Local, message, type localai } from '../../lib/api';
import { bytes } from '../../lib/format';
import { confirm, toast } from '../../state/feedback';
import { installedVersion } from '../../state/localai';
import { config, saveSettings } from '../../state/settings';
import { modelInfo, modelTags } from '../../lib/modelInfo';
import { Icon } from '../../ui/Icon';
import { FitTag, SpeedCell } from './Computer';

const isEmbedder = (m: localai.Model) => /embed|bert/i.test(m.name + m.family);

export function Installed({ models }: { models: localai.Model[] }) {
  const c = config.value;

  const remove = async (name: string) => {
    if (!(await confirm(`Delete ${name}?`, 'Delete', 'It is removed from disk. You can download it again later.'))) return;
    try {
      await Local.Delete(name);
      installedVersion.value++;
    } catch (e) {
      toast(message(e));
    }
  };

  const chatModel = c?.chatProvider === 'ollama' ? c.chatModel : '';
  const embedModel = c?.embedProvider === 'ollama' ? c.embedModel : '';

  return (
    <section>
      <h2>Installed</h2>
      {models.length === 0 && <p class="muted small">No models yet. Pick one below.</p>}
      <ul class="rows">
        {models.map((m) => {
          const embed = isEmbedder(m);
          const inUse = m.name === chatModel || m.name === embedModel;
          return (
            <li key={m.name} class="row model-row" title={modelInfo(m.name)?.detail}>
              <span class="row-main">
                <span class="model-name">
                  {m.name}
                  {modelTags(m.name).map((t) => (
                    <span key={t} class="tag">
                      {t}
                    </span>
                  ))}
                </span>
                {!embed && (
                  <span class="model-fit">
                    <FitTag name={m.name} />
                    <SpeedCell model={m.name} />
                  </span>
                )}
              </span>
              <span class="muted">{[m.parameters, m.quantization].filter(Boolean).join(' · ')}</span>
              <span class="muted">{bytes(m.size)}</span>
              {inUse ? (
                <span class="in-use">{m.name === chatModel ? 'assistant' : 'search'}</span>
              ) : (
                <button
                  class="quiet-btn"
                  onClick={() =>
                    void (embed
                      ? saveSettings({ embedProvider: 'ollama', embedModel: m.name })
                      : saveSettings({ chatProvider: 'ollama', chatModel: m.name }))
                  }
                >
                  {embed ? 'Use for search' : 'Use for assistant'}
                </button>
              )}
              <button class="icon-btn row-hover" title="Delete from disk" onClick={() => void remove(m.name)}>
                <Icon name="trash" size={15} />
              </button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
