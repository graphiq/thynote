// An in-app colour picker (no native dialog): a saturation/brightness field,
// a hue strip, a hex field and a few suggestions. Fully keyboard-usable: the
// field and the strip are sliders that move with the arrow keys.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { useFocusTrap } from '../lib/a11y';
import { hexToHsv, hsvToHex, isHex } from '../lib/color';
import { onEscape } from '../lib/keys';
import './colorpicker.css';
import { place } from '../lib/zoom';

type Props = {
  value: string;
  label: string;
  /** Where to open (viewport coordinates of the swatch that opened it). */
  at: { x: number; y: number };
  suggestions?: string[];
  onChange: (hex: string) => void;
  onClose: () => void;
};

const clamp01 = (n: number) => Math.min(1, Math.max(0, n));

export function ColorPicker({ value, label, at, suggestions = [], onChange, onClose }: Props) {
  // Kept as HSV so the hue survives greys (where it can't be read back from hex).
  const [hsv, setHsv] = useState(() => hexToHsv(value));
  const [draft, setDraft] = useState(value);
  const box = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLDivElement>(null);
  const strip = useRef<HTMLDivElement>(null);
  useFocusTrap(box, true);

  // Outside changes (e.g. picking a suggestion) flow back in.
  useEffect(() => {
    if (value.toLowerCase() !== hsvToHex(...hsv)) setHsv(hexToHsv(value));
    setDraft(value);
  }, [value]);

  useEffect(() => {
    const off = onEscape(onClose);
    const outside = (e: MouseEvent) => !box.current?.contains(e.target as Node) && onClose();
    window.addEventListener('mousedown', outside, true);
    box.current?.querySelector<HTMLElement>('.cp-field')?.focus({ preventScroll: true });
    return () => {
      off();
      window.removeEventListener('mousedown', outside, true);
    };
  }, []);

  // Keep it on screen.
  useLayoutEffect(() => {
    const el = box.current!;
    const { width, height } = el.getBoundingClientRect();
    place(el, Math.max(8, Math.min(at.x, window.innerWidth - width - 8)), Math.max(8, Math.min(at.y, window.innerHeight - height - 8)));
  }, []);

  const set = (h: number, s: number, v: number) => {
    const next: [number, number, number] = [(h + 360) % 360, clamp01(s), clamp01(v)];
    setHsv(next);
    const hex = hsvToHex(...next);
    setDraft(hex);
    onChange(hex);
  };

  const drag = (el: HTMLElement | null, apply: (fx: number, fy: number) => void) => (e: PointerEvent) => {
    if (!el) return;
    el.setPointerCapture(e.pointerId);
    const move = (ev: PointerEvent) => {
      const r = el.getBoundingClientRect();
      apply(clamp01((ev.clientX - r.left) / r.width), clamp01((ev.clientY - r.top) / r.height));
    };
    move(e);
    el.onpointermove = move;
    el.onpointerup = () => (el.onpointermove = null);
  };

  const [h, s, v] = hsv;
  const stepKeys = (e: KeyboardEvent, onX: (d: number) => void, onY?: (d: number) => void) => {
    const big = e.shiftKey ? 5 : 1;
    const d = { ArrowRight: [1, 0], ArrowLeft: [-1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }[e.key];
    if (!d) return;
    e.preventDefault();
    if (d[0]) onX(d[0] * big);
    if (d[1]) (onY ?? onX)(d[1] * big);
  };

  return (
    <div class="cp" ref={box} role="dialog" aria-label={`${label} colour`}>
      <div
        ref={field}
        class="cp-field"
        style={{ backgroundColor: hsvToHex(h, 1, 1) }}
        role="slider"
        tabIndex={0}
        aria-label="Saturation and brightness"
        aria-valuetext={`saturation ${Math.round(s * 100)}%, brightness ${Math.round(v * 100)}%`}
        onPointerDown={(e) => drag(field.current, (fx, fy) => set(h, fx, 1 - fy))(e)}
        onKeyDown={(e) => stepKeys(e, (d) => set(h, s + d * 0.02, v), (d) => set(h, s, v + d * 0.02))}
      >
        <span class="cp-knob" style={{ left: `${s * 100}%`, top: `${(1 - v) * 100}%`, background: hsvToHex(h, s, v) }} />
      </div>
      <div
        ref={strip}
        class="cp-hue"
        role="slider"
        tabIndex={0}
        aria-label="Hue"
        aria-valuemin={0}
        aria-valuemax={360}
        aria-valuenow={Math.round(h)}
        onPointerDown={(e) => drag(strip.current, (fx) => set(fx * 359.9, s, v))(e)}
        onKeyDown={(e) => stepKeys(e, (d) => set(h + d * 3, s, v))}
      >
        <span class="cp-hue-knob" style={{ left: `${(h / 360) * 100}%`, background: hsvToHex(h, 1, 1) }} />
      </div>
      <div class="cp-row">
        <span class="cp-preview" style={{ background: hsvToHex(h, s, v) }} aria-hidden="true" />
        <input
          class="field cp-hex"
          aria-label="Hex colour"
          spellcheck={false}
          maxLength={7}
          value={draft}
          onInput={(e) => {
            let t = e.currentTarget.value.trim();
            if (t && !t.startsWith('#')) t = '#' + t;
            setDraft(t);
            if (isHex(t)) {
              setHsv(hexToHsv(t));
              onChange(t.toLowerCase());
            }
          }}
          onKeyDown={(e) => e.key === 'Enter' && onClose()}
        />
      </div>
      {suggestions.length > 0 && (
        <div class="cp-suggest" role="group" aria-label="Suggestions">
          {suggestions.map((c) => (
            <button key={c} class="cp-swatch" style={{ background: c }} title={c} aria-label={c} aria-pressed={c === value.toLowerCase()} onClick={() => onChange(c)} />
          ))}
        </div>
      )}
    </div>
  );
}
