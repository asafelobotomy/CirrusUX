// Signing the server in to Proton Pass from the panel (internal/passwords,
// connect.go). The link and the vaults' names are asked for while the wizard
// is open, and kept nowhere.
import { api, mode } from '../api.svelte';
import { live } from '../state/live.svelte';
import { sendAction } from '../state/send';
import { pollCommand, type Command } from '../state/poll';
import { now } from '../time.svelte';
import { readProgress, type Progress } from './passwordsWire';

export const signin = $state({ p: { step: '' } as Progress, lost: false });

let asking = 0;
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));
const over = () => signin.p.step === 'done' || signin.p.step === 'failed';

async function ask(): Promise<Progress | null> {
  try {
    const { id } = await api<{ id: string }>('/api/actions', { method: 'POST', body: JSON.stringify({ action: 'passwords_progress' }) });
    const r = await pollCommand(() => api<Command>(`/api/actions/${id}`), { waitMs: 40_000, intervalMs: 400 });
    return r.kind === 'command' && r.command.state === 'done' ? readProgress(r.command.output?.[0]) : null;
  } catch {
    return null;
  }
}

/** Follows the sign-in until it ends or stop() is called. */
async function follow(): Promise<void> {
  const mine = ++asking;
  let silent = 0;
  while (mine === asking && !over()) {
    const p = await ask();
    if (mine !== asking) return;
    silent = p ? 0 : silent + 1;
    signin.lost = silent >= 3;
    if (p?.step) signin.p = p;
    if (!over()) await wait(1500);
  }
}

export function stop(): void { asking++; }

/** A sign-in that is going on already, after the page was reloaded. */
export async function resume(): Promise<boolean> {
  if (!mode.live) return false;
  const p = await ask();
  if (!p || !['starting', 'open', 'choose', 'saving'].includes(p.step)) return false;
  signin.p = p;
  void follow();
  return true;
}

export async function start(extra: string): Promise<void> {
  signin.p = { step: 'starting' };
  signin.lost = false;
  if (!mode.live) {
    await wait(700);
    signin.p = { step: 'open', url: 'https://account.proton.me/' };
    return;
  }
  const c = await sendAction({ action: 'passwords_signin', secret: extra }, `Started signing ${mode.server} in to Proton Pass`, true);
  if (c?.state !== 'done') { signin.p = { step: 'failed', error: c?.error ?? `No answer from ${mode.server}` }; return; }
  void follow();
}

export async function choose(places: number[]): Promise<void> {
  if (!mode.live) {
    signin.p = { step: 'done' };
    const last = { end: now(), ok: true, items: 214, vaults: places.length, bytes: 2.4e6 };
    live.passwords = { ...live.passwords, on: true, copies: (live.passwords?.copies ?? 0) + 1, last, good: last };
    return;
  }
  const c = await sendAction({ action: 'passwords_choose', args: { options: places.join(',') } }, 'Chose the vaults to copy', true);
  if (c?.state === 'done') signin.p = { step: 'saving' };
  else signin.p = { ...signin.p, error: c?.error ?? `No answer from ${mode.server}` };
}

/** Stops it, which signs the server out of Proton. */
export function cancel(): void {
  stop();
  if (mode.live && signin.p.step && !over()) void sendAction({ action: 'passwords_cancel' }, 'Stopped signing in to Proton Pass');
  signin.p = { step: '' };
}

/** The demo's stand-in for signing in at Proton. */
export function demoSignedIn(): void {
  if (!mode.live) signin.p = { step: 'choose', vaults: ['Personal', 'Family', 'Work'], copied: live.passwords?.on ? [0, 1] : [] };
}
