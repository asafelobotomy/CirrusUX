// Sending an action to the server through the gateway and waiting for it.
import { suggestedQuery, toast } from './ui.svelte';
import { api, mode, sleeps } from '../api.svelte';
import { expectJob, loadChangelog, refreshSoon } from '../sync.svelte';
import { agentCan, needsAgent, notAllowed, UPDATE_HINT } from './live.svelte';
import { pollCommand, type Command } from './poll';
import { doing, failedText } from './doing';

export type { Command };
export type Opts = { source?: 'assistant' };

export interface ActionReq {
  action: string;
  args?: Record<string, string>;
  /** A key typed for this one action. Never keep it or show it. */
  secret?: string;
}

/** Decision D3, for servers that sleep. */
export const d3 = () => (sleeps() ? ` ${mode.server} stays awake for at least 10 minutes after.` : '');

/** True (with a toast) when the action can't go ahead: offline, or the server's agent doesn't know it. */
export function offline(action?: string): boolean {
  if (mode.offline) {
    toast("You're offline. Actions need the gateway.", 'warn');
    return true;
  }
  if (mode.live && action && mode.cannot.includes(action)) {
    toast(`${notAllowed()}.`, 'warn');
    return true;
  }
  if (mode.live && action && !agentCan(action)) {
    toast(`${UPDATE_HINT}. Upgrade it on the Updates page.`, 'warn');
    return true;
  }
  return false;
}

/** Actions whose work goes on as a job after they are answered (the agent's startsJob). */
const startsJob = (action: string): boolean => action.startsWith('app_') || ['os_check', 'os_upgrade', 'storage_scan', 'archive_delete', 'self_upgrade', 'self_rollback', 'backup_check'].includes(action);

/** Sends an action to the server through the gateway and waits for the result. */
export async function sendAction(req: ActionReq, label: string, quiet = false, opts: { where?: string; waitMs?: number } = {}): Promise<Command | null> {
  if (mode.live && !agentCan(req.action) && !req.action.startsWith('git_') && !req.action.startsWith('gateway_')) {
    // The gateway refuses it too; this saves the round trip and says why.
    toast(`${label}: ${needsAgent(req.action)}.`, 'warn');
    return null;
  }
  try {
    const { id } = await api<{ id: string }>(`/api/actions${suggestedQuery()}`, { method: 'POST', body: JSON.stringify(req) });
    if (!quiet) toast(`${doing(label) || label}: sent to ${opts.where ?? mode.server}…`, 'info');
    if (startsJob(req.action)) expectJob();
    const r = await pollCommand(() => api<Command>(`/api/actions/${id}`), { waitMs: opts.waitMs ?? 5 * 60_000 });
    void loadChangelog();
    refreshSoon();
    if (r.kind === 'lost') {
      // The action may well have run: don't say it failed.
      if (!quiet) toast(`${doing(label) || label}: lost contact with the gateway. Check Activity to see if it worked.`, 'warn');
      return null;
    }
    const c = r.command;
    if (!quiet) {
      if (c.state === 'done') toast(`${label}. Saved in Activity.`, 'ok');
      else toast(failedText(label, c.error ?? `no answer from ${opts.where ?? mode.server}`), 'warn');
    }
    return c;
  } catch (e) {
    toast((e as Error).message, 'warn');
    return null;
  }
}
