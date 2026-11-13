// What this computer can run (hardware + per-model fit estimates) and the
// speed tests the user has run. Speeds are remembered per device in
// localStorage: they describe this machine, not the user's data.
import { signal } from '@preact/signals';
import { Local, message, type app, type localai } from '../lib/api';
import { toast } from './feedback';

export const computer = signal<app.Computer | null>(null);
export const speeds = signal<Record<string, localai.Speed>>(read());
export const testing = signal<string | null>(null); // model being speed-tested

const KEY = 'thynote.speeds';

function read(): Record<string, localai.Speed> {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? '{}');
  } catch {
    return {};
  }
}

export async function loadComputer() {
  try {
    computer.value = await Local.Computer();
  } catch (e) {
    console.warn('computer:', e); // leave the section out rather than show a broken one
  }
}

export async function speedTest(model: string) {
  if (testing.peek()) return;
  testing.value = model;
  try {
    const s = await Local.SpeedTest(model);
    speeds.value = { ...speeds.peek(), [model]: s };
    try {
      localStorage.setItem(KEY, JSON.stringify(speeds.peek()));
    } catch {
      /* private mode: keep it for this session only */
    }
  } catch (e) {
    toast(message(e));
  } finally {
    testing.value = null;
  }
}
