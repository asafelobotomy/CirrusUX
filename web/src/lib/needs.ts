// What is waiting for a decision: Home's "Needs you" list and the number
// beside Home. Each comes from something the panel already knows, says what
// it is in a sentence, and opens the page where it can be dealt with.
import type { Component } from 'svelte';
import * as I from './icons';
import { has, isOwner, mode } from './api.svelte';
import { fmtBytes, fmtGb } from './format';
import { isNewer } from './release';
import { diskName } from './storage/disks';
import { live } from './state/live.svelte';
import { release } from './state/release.svelte';
import { pendingUpdates, store } from './state/store.svelte';
import { waitingLogins } from './state/vault.svelte';
import { go, type Route } from './state/ui.svelte';
import { wizard } from './setup/wizard.svelte';
import { fmtAgo, fmtDayTime } from './time.svelte';

export interface Need {
  id: string;
  tone: 'accent' | 'warn' | 'bad';
  icon: Component;
  title: string;
  detail: string;
  action: string;
  /** Said in a few words, for the phone's summary. */
  short: string;
  route: Route;
  sub?: string;
}

const s = (n: number) => (n === 1 ? '' : 's');

function releaseNeed(): Need[] {
  if (!release.latest) return [];
  const machines = [
    ...(live.install?.managed && isNewer(release.latest, live.install.current ?? '') ? [`${mode.server} is on ${live.install.current}`] : []),
    ...(mode.setup === 'split' && release.gateway.managed && isNewer(release.latest, release.gateway.current ?? '') ? [`${mode.gateway} is on ${release.gateway.current}`] : []),
  ];
  if (!machines.length) return [];
  return [{
    id: 'release', tone: 'accent', icon: I.RefreshCw, title: `CirrusUX ${release.latest} is ready`,
    detail: `${machines.join(' and ')}. You can go back afterwards.`, action: 'Review', short: 'an update', route: 'updates',
  }];
}

function backupNeeds(): Need[] {
  if (!has('backup')) return [];
  const out: Need[] = [];
  const run = live.lastBackupRun;
  if (run && !run.ok && !run.running)
    out.push({ id: 'backup-failed', tone: 'bad', icon: I.Archive, title: 'The last backup failed', detail: `It ended ${fmtAgo(run.end)}${run.summary ? `: ${run.summary}` : ''}.`, action: 'Open backups', short: 'a failed backup', route: 'backups' });
  const copy = live.backupCopy;
  if (copy?.last && !copy.last.ok && !copy.running)
    out.push({ id: 'copy-failed', tone: 'warn', icon: I.Archive, title: "Backups aren't reaching their second place", detail: `${copy.where}: ${copy.last.error ?? 'the last copy failed'}`, action: 'Open backups', short: 'a failed copy', route: 'backups' });
  const pw = live.passwords;
  if (pw?.on && pw.last && !pw.last.ok && !pw.running)
    out.push({ id: 'passwords-failed', tone: 'warn', icon: I.Lock, title: "Proton Pass isn't being copied", detail: `${pw.last.error ?? 'The last copy failed'}.`, action: 'Open backups', short: 'a failed copy', route: 'backups' });
  const plain = live.backups.filter((b) => !b.encrypted);
  if (plain.length && plain.length < live.backups.length)
    out.push({
      id: 'plain-backups', tone: 'warn', icon: I.Lock, title: plain.length === 1 ? 'One backup is not encrypted' : `${plain.length} backups are not encrypted`,
      detail: `${plain[0].file}${plain.length > 1 ? ` and ${plain.length - 1} more were` : ' was'} written without encryption.`, action: 'Open backups', short: 'a backup', route: 'backups',
    });
  return out;
}

function serviceNeeds(): Need[] {
  const out: Need[] = [];
  const bad = live.containers.filter((c) => c.health === 'unhealthy' || (c.health === 'exited' && !c.leftover));
  if (bad.length)
    out.push({ id: 'apps-down', tone: 'bad', icon: I.Package, title: bad.length === 1 ? `${bad[0].app} ${bad[0].health === 'unhealthy' ? 'is not answering' : 'has stopped'}` : `${bad.length} apps need attention`, detail: `${bad.map((c) => c.name).join(', ')}: ${bad.length === 1 ? bad[0].health : 'stopped or unhealthy'}.`, action: 'Review', short: bad.length === 1 ? 'an app' : 'some apps', route: 'installed' });
  const left = live.containers.filter((c) => c.leftover);
  if (left.length)
    out.push({ id: 'leftover', tone: 'warn', icon: I.Package, title: left.length === 1 ? '1 unused container' : `${left.length} unused containers`, detail: `${left.map((c) => c.name).join(', ')} ${left.length === 1 ? 'has exited and its image is' : 'have exited and their images are'} on :latest.`, action: 'Review', short: 'a leftover container', route: 'installed' });
  return out;
}

function passwordNeeds(): Need[] {
  if (!isOwner()) return [];
  return waitingLogins().map((l): Need => ({
    id: `password-${l.app}`, tone: 'accent', icon: I.KeyRound, title: `${l.for} has a password for you`, detail: 'It is shown once.', action: 'Open the app', short: "an app's password", route: 'apps', sub: l.app,
  }));
}

function securityNeeds(): Need[] {
  const out: Need[] = [];
  const sec = live.security;
  if (sec?.clamav?.infected)
    out.push({ id: 'infected', tone: 'bad', icon: I.ShieldAlert, title: `The virus scan found ${sec.clamav.infected} file${s(sec.clamav.infected)}`, detail: `Scanned ${fmtAgo(sec.clamav.at)}.`, action: 'Open security', short: 'a virus scan', route: 'security' });
  const broken = sec?.firewall.filter((f) => !f.ok) ?? [];
  if (broken.length)
    out.push({ id: 'firewall', tone: 'bad', icon: I.ShieldAlert, title: 'A firewall rule is missing', detail: `${broken.map((f) => f.chain).join(', ')} changed since setup.`, action: 'Open security', short: 'the firewall', route: 'security' });
  return out;
}

function updateNeeds(): Need[] {
  const out: Need[] = [];
  const apps = has('apps') ? pendingUpdates() : [];
  if (apps.length)
    out.push({ id: 'app-updates', tone: 'accent', icon: I.RefreshCw, title: apps.length === 1 ? `${apps[0].name} has an update` : `${apps.length} apps have updates`, detail: apps.map((u) => `${u.name} ${u.latest}`).join(', ') + '.', action: 'Review', short: 'app updates', route: 'updates' });
  const sec = store.os?.packages.filter((p) => p.security).length ?? 0;
  if (sec)
    out.push({ id: 'os-security', tone: 'warn', icon: I.ShieldCheck, title: `${sec} security update${s(sec)} for the operating system`, detail: `Found ${fmtAgo(store.os!.checked)}, among ${store.os!.packages.length} package${s(store.os!.packages.length)}.`, action: 'Review', short: 'security updates', route: 'updates' });
  if (store.os?.rebootRequired)
    out.push({ id: 'reboot', tone: 'warn', icon: I.RotateCcw, title: `${mode.server} needs a restart`, detail: 'To finish the last package update.', action: 'Open updates', short: 'a restart', route: 'updates' });
  return out;
}

function storageNeeds(): Need[] {
  const out: Need[] = live.disks.filter((k) => k.health === 'warn' || k.health === 'failing').map((k): Need => ({
    id: `smart-${k.device}`, tone: k.health === 'failing' ? 'bad' : 'warn', icon: I.HardDrive, title: k.health === 'failing' ? `${diskName(k)} is failing` : `${diskName(k)} needs watching`,
    detail: `${k.health === 'failing' ? 'Back up what is on it and replace it. ' : ''}${(k.problems ?? []).map((p) => `${p.text}.`).join(' ')}`.trim(), action: 'Open storage', short: 'a worn disk', route: 'storage',
  }));
  const seen = new Set<string>();
  for (const r of store.storage?.roots ?? []) {
    const key = `${r.diskSize}/${r.diskFree}`; // folders on one disk share it
    if (!r.diskSize || seen.has(key) || r.diskFree / r.diskSize > 0.1) continue;
    seen.add(key);
    out.push({ id: `disk-${r.path}`, tone: 'warn', icon: I.HardDrive, title: `The disk holding ${r.label} is almost full`, detail: `${fmtBytes(r.diskFree, true)} free of ${fmtBytes(r.diskSize, true)}.`, action: 'Open storage', short: 'a full disk', route: 'storage' });
  }
  if (!store.storage && live.disk && live.disk.usedGb / live.disk.totalGb > 0.9)
    out.push({ id: 'disk', tone: 'warn', icon: I.HardDrive, title: 'The disk is almost full', detail: `${fmtGb(live.disk.totalGb - live.disk.usedGb)} free of ${fmtGb(live.disk.totalGb)}.`, action: 'Open storage', short: 'a full disk', route: 'storage' });
  return out;
}

function networkNeeds(): Need[] {
  const p = live.netEdit?.pending;
  if (!p) return [];
  return [{ id: 'net', tone: 'bad', icon: I.Network, title: 'Keep the network change?', detail: `${p.what}. Otherwise it undoes itself.`, action: 'Open network', short: 'a network change', route: 'network' }];
}

function setupNeed(): Need[] {
  if (wizard.view?.state !== 'left') return [];
  const until = wizard.view.server?.window;
  return [{ id: 'setup', tone: 'accent', icon: I.WandSparkles, title: 'Finish setup', detail: `Your answers are saved.${until ? ` Optional pages can be switched on here until ${fmtDayTime(new Date(until))}.` : ''}`, action: 'Continue', short: 'the rest of setup', route: 'setup' }];
}

const RANK = { bad: 0, accent: 1, warn: 2 };

/** Everything waiting, the worst first. */
export const needs = (): Need[] =>
  [...setupNeed(), ...networkNeeds(), ...serviceNeeds(), ...passwordNeeds(), ...securityNeeds(), ...backupNeeds(), ...storageNeeds(), ...releaseNeed(), ...updateNeeds()].sort((a, b) => RANK[a.tone] - RANK[b.tone]);

export const openNeed = (n: Need): void => go(n.route, n.sub);

/** The number beside a page in the menu. */
export function countFor(route: Route): number {
  const all = needs();
  if (route === 'home') return all.length;
  if (route === 'notices') return live.unread;
  return route === 'updates' ? all.filter((n) => n.route === 'updates').length : 0;
}

const WORDS = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten'];
/** Small numbers in words, as a sentence starts. */
export const inWords = (n: number): string => WORDS[n] ?? String(n);
