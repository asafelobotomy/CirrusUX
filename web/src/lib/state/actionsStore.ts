// Confirmations for CirrusStore apps, storage and the archive, and OS updates.
import { ask } from './ui.svelte';
import { fmtDayTime, now } from '../time.svelte';
import { mode } from '../api.svelte';
import { refreshSoon } from '../sync.svelte';
import { BUILT_IN, cleanOptions, newFolders, sourceLabel, type AppOptions, type CatalogueApp } from '../catalogue';
import { defaults } from './appDefaults.svelte';
import { definitionOf } from '../store/own';
import { demoConfigure, demoJob, demoOwn, store, type ArchiveEntry, type InstalledApp } from './store.svelte';
import { d3, offline, sendAction } from './send';


// ---- CirrusStore (docs/history/PHASES-4-6 §5c) ----

/** Installs an app: the confirmation shows the exact file the server writes. */
export function confirmInstall(app: CatalogueApp, options: AppOptions, preview: { file: string; content: string } | null): void {
  if (offline()) return;
  const signed = app.source && app.source !== BUILT_IN ? ` From ${sourceLabel(app.source)}, whose signature is checked first.` : '';
  ask({
    title: `Install ${app.name}?`,
    body: `Downloads ${app.image}:${app.tag}, writes the file below and starts it.${signed}${d3()}`,
    command: `cirrusux-helper app-job (install ${app.id})`,
    undo: `Remove ${app.name}; its folder is archived`,
    confirmLabel: 'Install',
    changelog: `Started installing ${app.name}`,
    preview: preview ?? undefined,
    run: () => {
      if (!mode.live) return demoJob('install', app);
      void sendAction({ action: 'app_install', args: { app: app.id, store: app.source || BUILT_IN, options: JSON.stringify(cleanOptions(app, options)) } }, `Started installing ${app.name}`).then(() =>
        refreshSoon(),
      );
    },
  });
}

/** Installs an app of the owner's own, or puts a changed definition in the
 *  place of the one it runs with. */
export function confirmOwn(app: CatalogueApp, options: AppOptions, change: boolean, preview: { file: string; content: string } | null): void {
  if (offline()) return;
  const all = app.services?.length ? `${app.services.length + 1} images` : `${app.image}:${app.tag}`;
  ask({
    title: change ? `Change ${app.name}?` : `Install ${app.name}?`,
    body: change
      ? `Downloads ${all}, stops ${app.name} to back up its settings and data, then starts it with the file below. If that fails, what runs now comes back.${d3()}`
      : `Nobody has checked this app: only run images you trust. Downloads ${all}, writes the file below and starts it.${d3()}`,
    command: `cirrusux-helper app-job (${change ? 'update' : 'install'} ${app.id})`,
    undo: change ? undefined : `Remove ${app.name}; its folder is archived`,
    confirmLabel: change ? 'Change' : 'Install',
    changelog: `Started ${change ? 'changing' : 'installing'} ${app.name}`,
    preview: preview ?? undefined,
    run: () => {
      if (!mode.live) return demoOwn(app, change);
      // A change sends every choice: one left out would stay as it was.
      const sent = change ? options : cleanOptions(app, options);
      void sendAction({ action: 'app_own', args: { app: app.id, definition: JSON.stringify(definitionOf(app)), options: JSON.stringify(sent) } }, `Started ${change ? 'changing' : 'installing'} ${app.name}`).then(() => refreshSoon());
    },
  });
}

/** Changes an installed app's choices: it restarts with them, on the same
 *  version and data. */
export function confirmConfigure(app: CatalogueApp, options: AppOptions): void {
  if (offline()) return;
  const clean = cleanOptions(app, options);
  ask({
    title: `Change ${app.name}'s settings?`,
    body: `Restarts ${app.name} with the new choices. Its version and data stay. If it doesn't start, the old settings come back.${d3()}`,
    command: `cirrusux-helper app-job (configure ${app.id})`,
    undo: `Put ${app.name}'s settings back`,
    confirmLabel: 'Change',
    changelog: `Started changing ${app.name}'s settings`,
    run: () => {
      if (!mode.live) return demoConfigure(app, clean);
      void sendAction({ action: 'app_configure', args: { app: app.id, options: JSON.stringify(clean) } }, `Started changing ${app.name}'s settings`).then(() => refreshSoon());
    },
  });
}

/** Removes an app: stopped, and its folder moved to the archive. */
export function confirmRemove(app: CatalogueApp): void {
  if (offline()) return;
  ask({
    title: `Remove ${app.name}?`,
    body: `Its settings and data move to the archive on the Storage page, until you delete them there.${d3()}`,
    command: `cirrusux-helper app-job (remove ${app.id})`,
    noUndo: `Installing ${app.name} again starts it empty. Putting the archived folder back needs a terminal.`,
    confirmLabel: 'Remove',
    danger: true,
    changelog: `Started removing ${app.name} (its folder is archived)`,
    run: () => {
      if (!mode.live) return demoJob('remove', app);
      void sendAction({ action: 'app_remove', args: { app: app.id } }, `Started removing ${app.name}`).then(() => refreshSoon());
    },
  });
}

/** Moves an installed app to another version: an update, or back to the
 *  previous one. With definition, it moves to the newer signed definition
 *  CirrusStore offers from that source (new settings, ports or version). */
export function confirmUpdate(app: CatalogueApp, from: string, tag: string, digest: string, rollback = false, definition?: { source: string }): void {
  if (offline()) return;
  const what = definition && tag === from ? `${app.name}'s new definition` : tag;
  // A newer definition may use a folder the installed app has no choice for.
  const rec = store.installed.find((a) => a.id === app.id);
  const folders = definition && rec?.options ? newFolders(app, rec.options, store.host?.mediaRoots[0], defaults.now) : {};
  const added = Object.values(folders).length ? `It newly uses ${Object.values(folders).join(' and ')}, made if missing. ` : '';
  ask({
    title: rollback ? `Put ${app.name} back to ${tag}?` : `Update ${app.name} to ${what}?`,
    body:
      // Going back on today's data is the risky way when a copy from before exists.
      (rollback && rec?.previousData && rec.previousTag === tag ? `${tag} may not work with today's data: ${from} may have changed it. Back with old data is the safe way. ` : '') +
      (definition
        ? `Uses the newer settings and ports signed by ${sourceLabel(definition.source)}. `
        : '') +
      added +
      `Downloads ${app.image}:${tag}, stops ${app.name} to back up its settings and data, then starts it. ` +
      `If that fails, ${from} comes back with its settings.${d3()}`,
    command: `cirrusux-helper app-job (update ${app.id}: ${from} → ${tag})`,
    undo: tag === from ? undefined : `Update ${app.name} back to ${from}`,
    confirmLabel: rollback ? 'Go back' : 'Update',
    changelog: rollback ? `Started putting ${app.name} back to ${tag}` : `Started updating ${app.name} to ${tag}`,
    run: () => {
      if (!mode.live) return demoJob('update', app, tag);
      const args: Record<string, string> = { app: app.id, tag, digest };
      if (definition) args.store = definition.source;
      if (Object.keys(folders).length) args.options = JSON.stringify({ media: folders });
      void sendAction({ action: 'app_update', args }, rollback ? `Started putting ${app.name} back to ${tag}` : `Started updating ${app.name} to ${tag}`).then(() => refreshSoon());
    },
  });
}

/** Going back to the version before with the data from then, for an app
 *  whose new version changed its data. */
export function confirmBackWithData(app: CatalogueApp, a: InstalledApp): void {
  if (offline() || !a.previousTag || !a.previousDigest || !a.previousData) return;
  const [tag, digest] = [a.previousTag, a.previousDigest];
  ask({
    title: `Put ${app.name} back to ${tag} with its old data?`,
    body:
      `Everything added or changed in ${app.name} since ${fmtDayTime(a.previousData)} is gone from the app. ` +
      `It is kept in the archive. Your media folders stay as they are now. If ${tag} doesn't start, ${a.tag} comes back with today's data.${d3()}`,
    command: `cirrusux-helper app-job (update ${app.id}: ${a.tag} → ${tag}, with its data from before)`,
    undo: `Update ${app.name} back to ${a.tag}, with today's data`,
    confirmLabel: 'Go back',
    changelog: `Started putting ${app.name} back to ${tag} with its data from then`,
    run: () => {
      if (!mode.live) return demoJob('update', app, tag);
      void sendAction({ action: 'app_update', args: { app: app.id, tag, digest, data: 'before' } }, `Started putting ${app.name} back to ${tag}`).then(() => refreshSoon());
    },
  });
}

// ---- storage and the archive (docs/history/PHASES-4-6 §6c) ----

/** Measures the folders and lists the archive: a job, since it reads everything. */
export async function measureStorage(): Promise<void> {
  if (offline()) return;
  if (!mode.live) {
    const at = demoOSJob('storage-scan', ['Measuring folders'], 'Measured 2 folder(s); 3 item(s) in the archive');
    setTimeout(() => store.storage && (store.storage.measured = now()), at);
    return;
  }
  await sendAction({ action: 'storage_scan' }, 'Measured the storage', true);
  refreshSoon();
}

/** The second step of deleting from the archive: type its name. The first
 *  step, the review of exactly what goes, is on the Storage page. */
export function confirmArchiveDelete(e: ArchiveEntry, what: string): void {
  if (offline()) return;
  ask({
    title: `Delete ${what}?`,
    body: `Deletes ${e.name} for good.${d3()}`,
    command: `cirrusux-helper archive-delete ${e.name}`,
    confirmLabel: 'Delete for good',
    danger: true,
    typed: e.name,
    changelog: `Deleted ${e.name} from the archive`,
    run: () => {
      if (!mode.live) {
        const at = demoOSJob('archive-delete', [`Deleting ${e.name}`], `${e.name} is deleted`);
        setTimeout(() => store.storage && (store.storage.archive = store.storage.archive.filter((x) => x.name !== e.name)), at);
        return;
      }
      void sendAction({ action: 'archive_delete', args: { name: e.name, confirm: e.name } }, `Deleted ${e.name} from the archive`).then(() => refreshSoon());
    },
  });
}

// ---- OS updates (docs/history/PHASES-4-6 §6b) ----

/** Refreshes the package lists and lists what's upgradable: a job on the server. */
export async function checkOS(): Promise<void> {
  if (offline()) return;
  if (!mode.live) {
    const job = demoOSJob('os-check', ['Refreshing the package lists', 'Listing upgradable packages'], '3 package updates available');
    setTimeout(() => {
      store.os = {
        checked: now(),
        packages: [
          { name: 'openssl', from: '3.5.1-1', to: '3.5.1-1+deb13u1', security: true },
          { name: 'tzdata', from: '2026a-0+deb13u1', to: '2026b-0+deb13u1' },
          { name: 'systemd', from: '257.8-1~deb13u1', to: '257.9-1~deb13u1' },
        ],
      };
    }, job);
    return;
  }
  await sendAction({ action: 'os_check' }, 'Checked for OS updates', true);
  refreshSoon();
}

/** Installs the pending OS updates. apt can't undo them, so the dialog says so. */
export function confirmOSUpgrade(count: number): void {
  if (offline()) return;
  ask({
    title: `Install ${count} OS package update${count === 1 ? '' : 's'}?`,
    body:
      `Updates packages on ${mode.server} and may add new ones they need. Nothing is removed, and config files you changed are kept. ` +
      `To go back, you need a system backup.${d3()}`,
    command: 'cirrusux-helper os-upgrade (apt-get upgrade --with-new-pkgs)',
    confirmLabel: 'Install updates',
    changelog: 'Started installing OS package updates',
    run: () => {
      if (!mode.live) {
        const n = store.os?.packages.length ?? 0;
        const at = demoOSJob('os-upgrade', ['Refreshing the package lists', `Installing ${n} packages`, 'Listing upgradable packages'], `Installed ${n} package update${n === 1 ? '' : 's'}`);
        setTimeout(() => (store.os = { checked: now(), packages: [], rebootRequired: true, upgraded: now(), upgradedCount: n }), at);
        return;
      }
      void sendAction({ action: 'os_upgrade' }, 'Started installing OS package updates').then(() => refreshSoon());
    },
  });
}

function demoOSJob(action: 'os-check' | 'os-upgrade' | 'storage-scan' | 'archive-delete', steps: string[], done: string): number {
  const job = { id: Math.random().toString(16).slice(2, 10), action, app: action.startsWith('os') ? 'os' : 'storage', name: action.startsWith('os') ? 'Operating system' : 'Storage', state: 'running' as const, step: steps[0], started: now(), finished: null };
  store.jobs.unshift(job);
  steps.forEach((s, i) => setTimeout(() => (store.jobs.find((j) => j.id === job.id)!.step = s), i * 1000));
  const end = steps.length * 1000;
  setTimeout(() => Object.assign(store.jobs.find((j) => j.id === job.id)!, { state: 'done', step: done, finished: now() }), end);
  return end;
}
