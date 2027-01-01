// Live mode: keeps the UI in step with the gateway. Polls only the gateway
// (wherever it runs), never a sleeping server, and only while the tab is visible.
import { api, ApiError, mode } from './api.svelte';
import type { Secret } from './vault/describe';
import type { AccessInfo, NetEdit, NetworkInfo } from './access';
import { OWN, type AppOptions } from './catalogue';
import type { BuildLimits } from './git/builds';
import { readCopy, type WireCopy } from './backups/copy';
import { readPasswords, type WirePasswords } from './backups/passwordsWire';
import { live } from './state/live.svelte';
import { power, type PowerState } from './state/power.svelte';
import { settings } from './state/settings.svelte';
import { boards, OVERVIEW } from './state/layout.svelte';
import { loadCatalogue, runningJob, store, type AppsHost, type ArchiveEntry, type StorageResult } from './state/store.svelte';
import { toast } from './state/ui.svelte';
import { fmtTime, useRealClock } from './time.svelte';
import { setPersistence } from './demo/store';
import { containerLabel } from './apps';
import { createSaveQueue, type SaveOutcome } from './saveQueue';
import type { Health, Usage } from './state/live.svelte';
import type { Disk } from './storage/disks';

// ---- wire types (dates arrive as strings) ----

interface Snap {
  takenAt: string;
  agentVersion?: string;
  install?: { managed: boolean; current?: string; previous?: string };
  protocol?: number;
  actions?: string[];
  bootAt: string;
  power: {
    since: string; lastActivity?: string; idleMin: number; graceMin: number;
    stayAwakeUntil?: string; stayAwakeForever?: boolean; reasons: string[];
    nextWakes: { at: string; unit: string }[];
  };
  containers: { name: string; image: string; tag: string; state: string; health: string; status: string; ports: number[]; upSince?: string; cpu?: number; memBytes?: number; netIn?: number; netOut?: number }[];
  usage?: Usage;
  disks?: Disk[];
  backups: { files: { name: string; at: string; bytes: number; encrypted: boolean }[]; lastRun?: { start: string; end: string; ok: boolean; summary: string }; nextRun?: string; runningSince?: string; copy?: WireCopy; passwords?: WirePasswords };
  disk?: { totalBytes: number; freeBytes: number; linkMbps: number };
  temps: number[];
  security?: { banned?: number; firewall: { chain: string; ok: boolean }[]; scanning?: boolean; clamav?: { at: string; files: number; infected: number } };
  features?: string[];
  timeline: { from: string; to?: string; state: 'awake' | 'asleep'; reason?: string }[];
  errors?: string[];
  apps?: { id: string; name: string; tag: string; digest?: string; previousTag?: string; previousDigest?: string; previousData?: string; runtime: string; mainPort: number; https?: boolean; url?: string; installed: string; source?: string; serial?: number; image?: string; options?: AppOptions }[];
  storage?: { measured: string; roots: StorageResult['roots']; archive: (Omit<ArchiveEntry, 'modified'> & { modified: string })[] };
  osUpdates?: { checked: string; packages: { name: string; from: string; to: string; security?: boolean }[]; rebootRequired?: boolean; upgraded?: string; upgradedCount?: number };
  jobs?: { id: string; action: 'install' | 'remove' | 'update' | 'configure' | 'password' | 'os-check' | 'os-upgrade' | 'storage-scan' | 'archive-delete' | 'self-upgrade' | 'self-rollback' | 'restore' | 'backup-check'; app: string; name: string; state: 'running' | 'done' | 'failed'; step: string; detail?: string; error?: string; started: string; finished?: string }[];
  appsHost?: AppsHost;
  access?: AccessInfo;
  network?: NetworkInfo;
  netEdit?: NetEdit;
  buildLimits?: BuildLimits;
  vault?: Secret[] | null;
}

interface StateResp {
  power: { state: PowerState; since?: string; wakeStep?: number; wakeError?: string; notice?: string };
  snapshot: Snap | null;
  unread?: number;
  compat?: { protocol: number; agentTooOld?: boolean; gatewayTooOld?: boolean };
}

const d = (s?: string | null) => (s ? new Date(s) : null);

function clearSampleData(): void {
  // Nothing from the sample data may pass for this server's: no report yet.
  power.since = new Date();
  power.lastSnapshot = new Date(0);
  Object.assign(live, {
    containers: [], changelog: [], lastBackupRun: null, backups: [], backupCopy: null, passwords: null, nextWakes: [], disk: null,
    folders: [], temps: [], usage: null, disks: [], timeline: [], security: null, updates: [], problems: [], access: null, network: null, netEdit: null, buildLimits: null,
  });
}

let lastWakeError = '';

function apply(st: StateResp): void {
  const p = st.power;
  power.state = p.state;
  if (p.since) power.since = new Date(p.since);
  power.wakeStep = p.wakeStep ?? 0;
  power.notice = p.notice ?? '';
  if (p.wakeError && p.wakeError !== lastWakeError) toast(p.wakeError, 'warn');
  lastWakeError = p.wakeError ?? '';

  live.unread = st.unread ?? 0;
  live.agentTooOld = st.compat?.agentTooOld ?? false;
  live.gatewayTooOld = st.compat?.gatewayTooOld ?? false;
  const s = st.snapshot;
  if (!s) {
    live.install = null; // no report yet: the sample install isn't this server's
    return;
  }
  const taken = new Date(s.takenAt);
  power.lastSnapshot = taken;
  if (mode.offline) {
    power.notice = `You're offline. Showing ${mode.server} as of ${fmtTime(taken)}.`;
  }
  power.lastActivity = d(s.power.lastActivity) ?? new Date(s.power.since);
  power.reasons = s.power.reasons ?? [];
  power.stayAwakeUntil = s.power.stayAwakeForever ? 'forever' : d(s.power.stayAwakeUntil);
  if (p.state === 'awake') power.since = new Date(s.power.since);

  live.idle = { idleMin: s.power.idleMin, graceMin: s.power.graceMin };
  live.nextWakes = s.power.nextWakes.map((w) => ({ at: new Date(w.at), unit: w.unit }));
  live.containers = s.containers.map((c) => ({
    id: c.name, name: c.name, app: containerLabel(c.name, s.apps ?? []), image: c.image, tag: c.tag,
    port: c.ports[0] ?? null, health: c.health as Health, upSince: d(c.upSince),
    restart: '', memMb: (c.memBytes ?? 0) / 1e6, cpu: c.cpu ?? null, netIn: c.netIn ?? null, netOut: c.netOut ?? null, leftover: c.tag === 'latest' && c.state !== 'running',
  }));
  live.backups = s.backups.files.map((f) => ({ file: f.name, at: new Date(f.at), sizeGb: f.bytes / 1e9, encrypted: f.encrypted }));
  live.nextBackup = d(s.backups.nextRun);
  live.backupCopy = readCopy(s.backups.copy);
  live.passwords = readPasswords(s.backups.passwords);
  const r = s.backups.lastRun;
  const since = d(s.backups.runningSince);
  live.lastBackupRun = since
    ? { start: since, end: since, ok: true, running: true, sizeGb: 0 }
    : r
    ? { start: new Date(r.start), end: new Date(r.end), ok: r.ok, running: false, summary: r.summary, sizeGb: live.backups[0]?.sizeGb ?? 0 }
    : null;
  live.disk = s.disk
    ? { totalGb: s.disk.totalBytes / 1e9, usedGb: (s.disk.totalBytes - s.disk.freeBytes) / 1e9, linkMbps: s.disk.linkMbps }
    : null;
  live.temps = s.temps ?? [];
  live.usage = s.usage ?? null;
  live.disks = s.disks ?? [];
  live.security = s.security
    ? { banned: s.security.banned ?? null, firewall: s.security.firewall ?? [], scanning: !!s.security.scanning,
        clamav: s.security.clamav ? { ...s.security.clamav, at: new Date(s.security.clamav.at) } : null }
    : null;
  live.access = s.access ? { ...s.access, users: s.access.users ?? [] } : null;
  live.netEdit = s.netEdit ?? null;
  live.network = s.network ?? null;
  live.buildLimits = s.buildLimits ?? null;
  live.timeline = s.timeline.map((t) => ({ from: new Date(t.from), to: d(t.to), state: t.state, reason: t.reason }));
  live.problems = s.errors ?? [];
  live.agentVersion = s.agentVersion ?? '';
  live.install = s.install ?? null;
  live.actions = s.actions ?? [];
  mode.features = s.features ?? [];
  store.installed = (s.apps ?? []).map((a) => ({ ...a, installed: new Date(a.installed), previousData: a.previousData ? new Date(a.previousData) : undefined }));
  store.jobs = (s.jobs ?? []).map((j) => ({ ...j, started: new Date(j.started), finished: d(j.finished) }));
  reloadOwn();
  store.host = s.appsHost ?? null;
  store.logins = s.vault ?? [];
  store.storage = s.storage ? { ...s.storage, measured: new Date(s.storage.measured), archive: (s.storage.archive ?? []).map((e) => ({ ...e, modified: new Date(e.modified) })) } : null;
  store.os = s.osUpdates ? { ...s.osUpdates, checked: new Date(s.osUpdates.checked), upgraded: d(s.osUpdates.upgraded) } : null;
}

/** An app of the owner's own is listed by the gateway once it's installed:
 *  the catalogue is read again when one comes, changes or goes. */
let ownApps: string | null = null;
function reloadOwn(): void {
  const now = store.installed.filter((a) => a.source === OWN).map((a) => `${a.id} ${a.serial} ${a.tag}`).join();
  if (ownApps !== null && ownApps !== now) void loadCatalogue(true);
  ownApps = now;
}

export async function refresh(): Promise<void> {
  try {
    apply(await api<StateResp>('/api/state'));
  } catch (e) {
    if (e instanceof ApiError && e.status === 403) toast('The gateway refused this login', 'warn');
    // Say so, rather than keep showing the last answer as if it were current.
    else {
      const asOf = power.lastSnapshot.getTime() > 0 ? `. Showing ${mode.server} as of ${fmtTime(power.lastSnapshot)}` : '';
      power.notice = `The gateway isn't answering${asOf}. Retrying…`;
    }
  }
}

/** The newest changes, as the panel's log has them. */
export async function fetchChanges(limit = 100): Promise<typeof live.changelog> {
  const entries = await api<{ at: string; who: string; what: string; id?: string; full?: boolean; job?: string; result?: string; undo?: string; undoAction?: { action: string; args?: Record<string, string> } }[]>(`/api/changelog?limit=${limit}`);
  return entries.map((e) => ({ ...e, at: new Date(e.at) }));
}

export async function loadChangelog(): Promise<void> {
  try {
    live.changelog = await fetchChanges();
  } catch (e) {
    console.warn("Couldn't load Activity. Showing the last copy", e);
  }
}

// ---- polling: fast while waking, slow otherwise, paused when hidden ----

let timer: ReturnType<typeof setTimeout> | undefined;

function schedule(): void {
  clearTimeout(timer);
  if (document.visibilityState !== 'visible') return;
  timer = setTimeout(async () => {
    await refresh();
    schedule();
  }, power.state === 'waking' || runningJob() || Date.now() < jobDue ? 2000 : 30_000);
}

// A job shows in the server's report a few seconds after its action is
// answered. Until then nothing says it is running, so the panel looks often.
let jobDue = 0;
export function expectJob(ms = 40_000): void {
  jobDue = Date.now() + ms;
  refreshSoon();
}

export function refreshSoon(): void {
  void refresh().then(schedule);
}

// ---- settings and boards live on the gateway ----

interface UIDoc { version: number; data: { settings?: typeof settings; boards?: typeof boards } | null }

let uiVersion = 0;
let lastSaved = '';

function currentUI() {
  return { settings: $state.snapshot(settings), boards: $state.snapshot(boards) };
}

function applyUI(doc: UIDoc): void {
  uiVersion = doc.version;
  if (doc.data?.settings) Object.assign(settings, doc.data.settings);
  if (doc.data?.boards?.list) {
    boards.list = doc.data.boards.list;
    boards.active = doc.data.boards.active ?? OVERVIEW;
  }
  lastSaved = JSON.stringify(currentUI());
}

// A save that couldn't reach the gateway is retried every 30 s and when the
// browser comes back online; the newest settings win.
let unsaved: string | null = null;
let retryTimer: ReturnType<typeof setTimeout> | undefined;

async function sendUI(json: string): Promise<SaveOutcome> {
  clearTimeout(retryTimer);
  let res: Response | null = null;
  try {
    res = await fetch('/api/ui', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'X-Cirrus-Request': '1' },
      body: JSON.stringify({ baseVersion: uiVersion, data: JSON.parse(json) }),
    });
  } catch (e) {
    console.warn("Couldn't save settings: no answer from the gateway", e);
  }
  // No answer, or tailscale serve answering for a gateway that's down. A 500
  // is the gateway itself refusing the save: that's handled below.
  if (!res || [502, 503, 504].includes(res.status)) {
    if (unsaved === null) toast("Can't reach the gateway. Your settings will be saved when it's back.", 'warn');
    unsaved = json;
    retryTimer = setTimeout(retrySave, 30_000);
    return 'drop';
  }
  const retried = unsaved !== null;
  unsaved = null;
  if (res.status === 409) {
    applyUI(await res.json());
    toast('Loaded newer settings from another device', 'warn');
    return 'drop';
  }
  if (!res.ok) {
    toast("Couldn't save settings", 'warn');
    return 'next';
  }
  uiVersion = (await res.json()).version;
  lastSaved = json;
  if (retried) toast('Settings saved', 'ok');
  return 'next';
}

const saveQueue = createSaveQueue(sendUI);
const saveUI = (json: string) => saveQueue.save(json);

function retrySave(): void {
  if (unsaved !== null) void saveUI(JSON.stringify(currentUI()));
}

export async function startLive(): Promise<void> {
  useRealClock();
  setPersistence(false);
  clearSampleData();
  try {
    const doc = await api<UIDoc>('/api/ui');
    if (doc.version > 0) applyUI(doc);
    else uiVersion = 0; // first run: this browser's settings become the gateway's
  } catch (e) {
    console.warn('Could not load settings from the gateway; using this browser\'s', e);
  }
  await Promise.all([refresh(), loadChangelog()]);
  schedule();
  window.addEventListener('online', retrySave);
  document.addEventListener('visibilitychange', () => (document.visibilityState === 'visible' ? refreshSoon() : clearTimeout(timer)));

  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  $effect.root(() => {
    $effect(() => {
      const json = JSON.stringify(currentUI());
      if (json === lastSaved) return;
      clearTimeout(saveTimer);
      saveTimer = setTimeout(() => void saveUI(json), 800);
    });
  });
}
