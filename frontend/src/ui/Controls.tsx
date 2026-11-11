import './controls.css';

export function Toggle({ on, onChange, label }: { on: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button class="toggle" role="switch" aria-checked={on} aria-label={label} onClick={() => onChange(!on)}>
      <span class="toggle-knob" />
    </button>
  );
}

export function Stepper({
  value,
  min,
  max,
  step = 1,
  unit,
  onChange,
}: {
  value: number;
  min: number;
  max: number;
  step?: number;
  unit?: string;
  onChange: (v: number) => void;
}) {
  const set = (v: number) => onChange(Math.max(min, Math.min(max, v)));
  return (
    <span class="stepper">
      <button onClick={() => set(value - step)} disabled={value <= min} aria-label="Less">
        −
      </button>
      <span class="stepper-value">
        {value}
        {unit && <span class="muted"> {unit}</span>}
      </span>
      <button onClick={() => set(value + step)} disabled={value >= max} aria-label="More">
        +
      </button>
    </span>
  );
}

export function Choice<T extends string>({
  value,
  options,
  onChange,
}: {
  value: T;
  options: { value: T; label: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <span class="choice" role="radiogroup">
      {options.map((o) => (
        <button key={o.value} role="radio" aria-checked={o.value === value} onClick={() => onChange(o.value)}>
          {o.label}
        </button>
      ))}
    </span>
  );
}
