import { useEffect, useState } from 'preact/hooks';

/**
 * How far through a time span we are: a thin ring with a filled wedge that
 * sweeps round like a clock face. Used for "what you're doing now", so the
 * accent carries information (time elapsed in the block), not decoration.
 */
export function Ring({ start, end, size = 14 }: { start: number; end: number; size?: number }) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => clearInterval(t);
  }, []);
  const done = Math.min(1, Math.max(0, (now - start) / Math.max(1, end - start)));
  const c = size / 2;
  const outer = c - 0.75;
  const r = c - 2.75; // wedge sits inside the ring with a hairline gap
  const a = done * 2 * Math.PI;
  const x = c + r * Math.sin(a);
  const y = c - r * Math.cos(a);
  const wedge =
    done >= 0.999
      ? null
      : `M${c} ${c} L${c} ${c - r} A${r} ${r} 0 ${done > 0.5 ? 1 : 0} 1 ${x.toFixed(2)} ${y.toFixed(2)} Z`;
  return (
    <svg class="ring" width={size} height={size} viewBox={`0 0 ${size} ${size}`} aria-hidden="true">
      <circle class="ring-track" cx={c} cy={c} r={outer} fill="none" stroke-width="1.5" />
      {wedge ? <path class="ring-fill" d={wedge} /> : <circle class="ring-fill" cx={c} cy={c} r={r} />}
    </svg>
  );
}
