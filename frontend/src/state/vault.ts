// Locked notes: encrypted with one password for all of them (internal/vault).
// The backend does the work; here is whether they're unlocked right now, and
// the steps around locking one.
import { signal } from '@preact/signals';
import { Sync, Vault, message, on, type vault as api } from '../lib/api';
import { ASSISTANT } from '../lib/assistant';
import { clear as clearChat } from './agent';
import { toast } from './feedback';
import { current, flush, reloadCurrent } from './notes';
import { reloadTree } from './tree';

export const vault = signal<api.Status>({ exists: false, open: false, locked: 0 });

/** What the password dialog is asking for (features/vault/VaultDialog). */
export type VaultStep = 'create' | 'unlock' | 'recover' | 'change' | 'renew';
export const vaultDialog = signal<{ step: VaultStep; resolve: (done: boolean) => void } | null>(null);

/** Open the password dialog; resolves once it's done (true) or cancelled. */
export function askVault(step: VaultStep): Promise<boolean> {
  vaultDialog.peek()?.resolve(false);
  return new Promise((resolve) => {
    vaultDialog.value = {
      step,
      resolve: (done) => {
        vaultDialog.value = null;
        resolve(done);
      },
    };
  });
}

export async function refreshVault() {
  try {
    vault.value = await Vault.Status();
  } catch (e) {
    toast(message(e));
  }
}

on('vault:changed', () => {
  void refreshVault();
  void reloadTree(); // real titles while it's open, "Locked note" otherwise
  if (current.peek()?.locked) void reloadCurrent();
});

/** Unlock the locked notes first if needed, or set the password the first time. */
async function ready(): Promise<boolean> {
  await refreshVault();
  const v = vault.peek();
  return v.open || askVault(v.exists ? 'unlock' : 'create');
}

export async function lockNote(id: string) {
  if (!(await ready())) return;
  const open = current.peek()?.id === id;
  try {
    if (open) await flush();
    const { stillPlain } = await Vault.Lock(id);
    clearChat(); // it may quote the note, and is sent along with the next request
    if (open) await reloadCurrent();
    const notes = [
      stillPlain && 'a file in it is also in another note, so it stays readable there',
      (await Sync.Status().catch(() => null))?.peers?.length && 'your other computers keep the copy they have',
    ].filter(Boolean);
    toast(notes.length ? `Locked. Note: ${notes.join(', and ')}.` : `Locked. ${ASSISTANT}, search and sync no longer see it.`, {
      ms: notes.length ? 9000 : undefined,
    });
  } catch (e) {
    toast(message(e));
  }
  await Promise.all([refreshVault(), reloadTree()]);
}

export async function removeLock(id: string) {
  if (!(await ready())) return;
  const open = current.peek()?.id === id;
  try {
    if (open) await flush();
    await Vault.Remove(id);
    if (open) await reloadCurrent();
    toast('The lock is removed. It’s an ordinary note again.');
  } catch (e) {
    toast(message(e));
  }
  await Promise.all([refreshVault(), reloadTree()]);
}

/** Lock everything again now, after saving what's on screen. */
export async function closeVault() {
  await flush();
  await Vault.Close();
}

// Using the app keeps it open; left alone, it closes by itself (Settings).
let told = 0;
function active() {
  const now = Date.now();
  if (!vault.peek().open || now - told < 10_000) return;
  told = now;
  void Vault.Touch();
}
for (const e of ['keydown', 'pointerdown', 'pointermove', 'wheel']) window.addEventListener(e, active, { capture: true, passive: true });
