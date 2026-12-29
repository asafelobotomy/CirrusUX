// Every action the panel can take, as a confirmation (PLAN §3.3, rules 2–3).
// Buttons, the command palette, Undo and the assistant all go through these.
// Live, the gateway queues the action for the server's agent and logs it; in demo
// mode it's simulated.
import { live } from './live.svelte';
import { allowSleep, power, sleep, stayAwake, wake } from './power.svelte';
import { ask, suggestedQuery, toast, type Confirm } from './ui.svelte';
import { now } from '../time.svelte';
import { containerCommand } from '../apps';
import { api, mode } from '../api.svelte';
import { loadChangelog, refreshSoon } from '../sync.svelte';
import { confirmGit } from '../git/actions';
import { installedApp, loadCatalogue, store } from './store.svelte';
import { d3, offline, sendAction, type ActionReq, type Opts } from './send';
import { confirmBackWithData, confirmRemove, confirmUpdate } from './actionsStore';
import { confirmAddKey, confirmCreateAccount, confirmLock, confirmRemoveAccount, confirmRemoveKey } from './actionsAccess';
import { confirmFiles } from './actionsFiles';
import { confirmDNS, confirmTailscale } from './actionsNetwork';

export { sendAction, type ActionReq } from './send';
export * from './actionsStore';
export * from './actionsRelease';
export * from './actionsAccess';
export * from './actionsNetwork';

async function liveWake(): Promise<void> {
  try {
    await api(`/api/wake${suggestedQuery()}`, { method: 'POST' });
    toast('Wake sent. Saved in Activity.', 'ok');
    void loadChangelog();
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
  refreshSoon();
}

export function confirmWake(o: Opts = {}): void {
  if (offline()) return;
  if (!mode.wake) {
    toast(`Waking isn't set up for ${mode.server} (CIRRUS_WAKE on the gateway).`, 'warn');
    return;
  }
  ask({
    ...o,
    title: `Wake ${mode.server}?`,
    body:
      mode.wakeVia === 'command'
        ? `It usually takes 20–30 seconds.`
        : `Sent from ${mode.gateway}. It usually takes 20–30 seconds.`,
    command: mode.wakeVia === 'command' ? 'CIRRUS_WAKE_CMD' : 'Wake-on-LAN magic packet',
    confirmLabel: 'Wake',
    changelog: `Woke ${mode.server}`,
    run: () => (mode.live ? void liveWake() : wake()),
  });
}

const holdLabel = (m: number | 'forever') => (m === 'forever' ? 'until you allow sleep' : `for ${m >= 60 ? m / 60 + ' h' : m + ' min'}`);

export function confirmStayAwake(minutes: number | 'forever', o: Opts = {}): void {
  if (offline('stay_awake')) return;
  const label = holdLabel(minutes);
  ask({
    ...o,
    title: `Keep ${mode.server} awake ${label}?`,
    body: 'It won\'t go to sleep by itself during this time.',
    command: `cirrusux-helper stay-awake ${minutes}`,
    undo: 'cirrusux-helper allow-sleep',
    confirmLabel: 'Keep awake',
    changelog: `Kept ${mode.server} awake ${label}`,
    run: () =>
      mode.live ? void sendAction({ action: 'stay_awake', args: { minutes: String(minutes) } }, `Kept ${mode.server} awake ${label}`) : stayAwake(minutes),
  });
}

export function confirmAllowSleep(o: Opts = {}): void {
  if (offline('allow_sleep')) return;
  ask({
    ...o,
    title: `Allow ${mode.server} to sleep?`,
    body: `${live.idle.idleMin ? `It sleeps after ${live.idle.idleMin} idle minutes again.` : 'It never sleeps by itself, so it stays on until you put it to sleep.'}`,
    command: 'cirrusux-helper allow-sleep',
    confirmLabel: 'Allow sleep',
    changelog: `Allowed ${mode.server} to sleep`,
    run: () => (mode.live ? void sendAction({ action: 'allow_sleep' }, `Allowed ${mode.server} to sleep`) : allowSleep()),
  });
}

export function confirmSleepNow(o: Opts = {}): void {
  if (offline('sleep_now')) return;
  ask({
    ...o,
    title: `Put ${mode.server} to sleep now?`,
    body: `Its apps stop until it wakes. It won't sleep during an install, update, backup or build.`,
    command: 'cirrusux-helper sleep-now',
    undoNote: mode.wake ? 'You can wake it here, in 20 to 30 seconds.' : undefined,
    confirmLabel: 'Sleep now',
    changelog: `Put ${mode.server} to sleep`,
    run: () => (mode.live ? void sendAction({ action: 'sleep_now' }, `Putting ${mode.server} to sleep`) : sleep()),
  });
}

export function confirmContainer(id: string, verb: 'restart' | 'stop' | 'start', o: Opts = {}): void {
  if (offline(`container_${verb}`)) return;
  const c = live.containers.find((x) => x.id === id || x.name === id);
  if (!c) return;
  const Verb = verb[0].toUpperCase() + verb.slice(1);
  const done = { start: 'Started', stop: 'Stopped', restart: 'Restarted' }[verb];
  const cmd = (v: string) => containerCommand(v, c.name, store.host?.runtime, store.installed);
  const undo: Record<string, string | undefined> = { stop: cmd('start'), start: cmd('stop'), restart: undefined };
  const confirm: Confirm = {
    ...o,
    title: `${Verb} ${c.app}?`,
    body:
      (verb === 'stop'
        ? `${c.app} stops working until you start it again.`
        : verb === 'restart'
          ? `${c.app} stops working for a few seconds.`
          : `Uses ${c.image}:${c.tag}.`) + d3(),
    command: cmd(verb),
    undo: undo[verb],
    danger: verb === 'stop',
    confirmLabel: Verb,
    changelog: `${done} ${c.app}`,
    run: () => {
      if (mode.live) {
        void sendAction({ action: `container_${verb}`, args: { name: c.name } }, `${done} ${c.app}`);
        return;
      }
      c.health = verb === 'stop' ? 'exited' : 'starting';
      c.upSince = verb === 'stop' ? null : now();
      if (verb !== 'stop') setTimeout(() => (c.health = c.id === 'jf' ? 'healthy' : 'running'), 2500);
    },
  };
  ask(confirm);
}

export function confirmBackup(o: Opts = {}): void {
  if (offline('backup_run')) return;
  ask({
    ...o,
    title: 'Back up now?',
    body: `It runs in the background on ${mode.server}.${d3()}`,
    command: 'cirrusux-helper backup-run',
    confirmLabel: 'Back up',
    changelog: 'Started a system backup',
    run: () => {
      if (mode.live) {
        void sendAction({ action: 'backup_run' }, 'Started a system backup');
        return;
      }
      if (live.lastBackupRun) live.lastBackupRun.running = true;
      setTimeout(() => {
        live.lastBackupRun = { start: now(), end: now(), ok: true, sizeGb: 2.0, running: false };
      }, 4000);
    },
  });
}

/** started: the server took it, so a scan runs from now. */
export function confirmScan(o: Opts = {}, started?: () => void): void {
  if (offline('av_run')) return;
  ask({
    ...o,
    title: 'Scan for viruses now?',
    body: `ClamAV checks the folders you chose. It can take over an hour, and never deletes files.${d3()}`,
    command: 'cirrusux-helper av-run',
    confirmLabel: 'Scan now',
    changelog: 'Started a virus scan',
    run: () => {
      if (mode.live) void sendAction({ action: 'av_run' }, 'Started a virus scan').then((c) => { if (c?.state === 'done') started?.(); });
    },
  });
}

/** Runs an action given by name, e.g. from an assistant proposal or an Undo. */
export async function confirmAction(req: ActionReq, o: Opts = {}): Promise<void> {
  const a = req.args ?? {};
  switch (req.action) {
    case 'wake':
      return confirmWake(o);
    case 'stay_awake':
      return confirmStayAwake(a.minutes === 'forever' ? 'forever' : Number(a.minutes), o);
    case 'allow_sleep':
      return confirmAllowSleep(o);
    case 'sleep_now':
      return confirmSleepNow(o);
    case 'container_start':
    case 'container_stop':
    case 'container_restart':
      return confirmContainer(a.name, req.action.slice('container_'.length) as 'start' | 'stop' | 'restart', o);
    case 'backup_run':
      return confirmBackup(o);
    case 'app_update': {
      // The catalogue loads on first use, so an Undo from Home may need it.
      await loadCatalogue();
      const app = installedApp(a.app);
      const rec = store.installed.find((x) => x.id === a.app);
      if (app && rec && a.data) {
        if (rec.previousData && rec.previousTag === a.tag) return confirmBackWithData(app, rec);
        toast(`Can't undo: ${app.name} was updated since, or the copy of its data is gone`, 'warn');
        return;
      }
      if (app && rec) return confirmUpdate(app, rec.tag, a.tag, a.digest, true);
      toast(`Can't undo: ${a.app} isn't available or installed`, 'warn');
      return;
    }
    case 'app_remove': {
      await loadCatalogue();
      const app = installedApp(a.app);
      if (app) return confirmRemove(app);
      toast(`Can't undo: ${a.app} isn't available any more`, 'warn');
      return;
    }
    case 'files_move':
    case 'files_permit':
    case 'files_delete':
    case 'files_restore':
      return confirmFiles(req, o);
    case 'ssh_key_add':
      return confirmAddKey(a.user, a.key, o);
    case 'ssh_key_remove': {
      const k = live.access?.users.find((u) => u.name === a.user)?.keys.find((x) => x.fingerprint === a.fingerprint);
      if (k) return confirmRemoveKey(a.user, k, o);
      toast(`Can't undo: ${a.user} no longer has that key`, 'warn');
      return;
    }
    case 'account_lock':
    case 'account_unlock':
      return confirmLock(a.user, req.action === 'account_lock', o);
    case 'account_create':
      return confirmCreateAccount(a.user, a.role === 'admin' ? 'admin' : 'user', o);
    case 'account_remove':
      return confirmRemoveAccount(a.user, o);
    case 'net_dns_set':
      return confirmDNS(a.servers, a.search, o);
    case 'net_tailscale_set':
      return confirmTailscale(a.dns === 'yes', a.routes === 'yes', o);
  }
  if (req.action.startsWith('git_')) return confirmGit(req, undefined, o);
}

/** Undo for a changelog entry the gateway logged with an undo action. */
export function confirmUndo(undo: ActionReq): void {
  // Git hosting runs on the gateway: no need to wake the server.
  if (power.state !== 'awake' && !undo.action.startsWith('git_')) {
    toast(`${mode.server} is asleep. Wake it first, then undo.`, 'warn');
    return;
  }
  void confirmAction(undo);
}
