// "This computer": the hardware that decides how local models run, a plain
// recommendation, and the per-model fit / speed bits used by the lists.
import { useEffect } from 'preact/hooks';
import type { localai } from '../../lib/api';
import { bytes } from '../../lib/format';
import { computer, loadComputer, speeds, speedTest, testing } from '../../state/computer';
import { config } from '../../state/settings';
import { Icon } from '../../ui/Icon';

export function ComputerSection() {
  const ctx = config.value?.localContext;
  useEffect(() => void loadComputer(), [ctx]); // fits depend on the context size
  const c = computer.value;
  if (!c) return null;
  const specs = [
    c.gpu ? `${c.gpu} · ${gbText(c.vram)} graphics memory` : 'No dedicated graphics card found',
    `${gbText(c.ram)} RAM`,
    c.cpu ? `${c.cpu.replace(/\s+with .*$/i, '')} (${c.cores} threads)` : `${c.cores} threads`,
  ];
  return (
    <section class="computer">
      <h2>This computer</h2>
      <p class="computer-specs">{specs.join(' · ')}</p>
      <p class="note-line computer-advice">
        <Icon name="spark" size={15} />
        <span>{c.advice}</span>
      </p>
      <p class="muted small">
        Estimates are for a {Math.round(c.context / 1024)}K context window (Settings › Local models). Test a model below for its real speed.
      </p>
    </section>
  );
}

const gbText = (b: number) => (b >= 1 << 30 ? `${Math.round((b / (1 << 30)) * 10) / 10} GB` : bytes(b));

/** How a model is expected to run here, as a short tag with a tooltip. */
export function FitTag({ name }: { name: string }) {
  const fit = computer.value?.fits?.[name];
  if (!fit) return null;
  const warn = fit.level === 'too_big' || fit.level === 'cpu' || (fit.level === 'split' && fit.gpuShare < 0.6);
  const share = fit.level === 'split' ? ` About ${Math.round(fit.gpuShare * 100)}% of it on the GPU.` : '';
  return (
    <span class="tag fit-tag" data-warn={warn} title={`${fit.detail}${share} Needs about ${gbText(fit.need)} of memory.`}>
      {fit.label}
    </span>
  );
}

/** The measured speed, or a button to measure it. */
export function SpeedCell({ model }: { model: string }) {
  const s: localai.Speed | undefined = speeds.value[model];
  const busy = testing.value === model;
  if (busy) return <span class="muted small speed">Testing… (loading can take a moment)</span>;
  return (
    <span class="speed">
      {s && (
        <span
          class="speed-result"
          data-slow={s.label === 'Slow' || s.label === 'Very slow'}
          title={`${s.detail} ${Math.round(s.gpuShare * 100)}% on the GPU.${s.loadSec > 1 ? ` Loading took ${s.loadSec.toFixed(1)} s.` : ''}`}
        >
          {s.label} · {Math.round(s.tokensPerSec)} tokens/s
        </span>
      )}
      <button class="link-btn" disabled={!!testing.value} onClick={() => void speedTest(model)}>
        {s ? 'Test again' : 'Test speed'}
      </button>
    </span>
  );
}
