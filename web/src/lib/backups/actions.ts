// Copies of the backups in a second place, and opening a backup again
// (docs/BACKUPS.md). Each is confirmed; the server checks all of it again.
import { live } from '../state/live.svelte';
import { ask, toast } from '../state/ui.svelte';
import { d3, offline, sendAction } from '../state/send';
import { store } from '../state/store.svelte';
import { mode } from '../api.svelte';
import { now } from '../time.svelte';
import { copyArgs, whereOf, type CopySettings } from './copy';

const kept = (n: number) => (n > 0 ? `The newest ${n} stay there; older ones are deleted there.` : 'All of them stay there, so it fills up in time.');

export function confirmCopySet(s: CopySettings, secret: string, saved: () => void): void {
  if (offline('backup_copy_set')) return;
  const where = whereOf(s);
  ask({
    title: `Copy backups to ${where}?`,
    body: `Every encrypted backup is sent there after it's made. ${kept(s.keep)}`,
    will: s.kind === 'sftp' ? [`${mode.server} makes a key of its own for this.`, 'Next, you add that key to the other machine.'] : undefined,
    command: `cirrusux-helper copy-set (${s.kind})`,
    undoNote: 'Stop copying at any time.',
    confirmLabel: 'Save',
    changelog: `Set backups to be copied to ${where}`,
    run: () => {
      if (mode.live) {
        void sendAction({ action: 'backup_copy_set', args: copyArgs(s), secret }, `Set backups to be copied to ${where}`).then((c) => { if (c?.state === 'done') saved(); });
        return;
      }
      live.backupCopy = { settings: s, where, last: null, publicKey: s.kind === 'sftp' ? 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDemoKeyOnly cirrusux-backup-copy' : undefined, hostKey: s.kind === 'sftp' ? 'SHA256:demo0demo0demo0demo0demo0demo0demo0demo00' : undefined };
      saved();
    },
  });
}

export function confirmCopyOff(): void {
  if (offline('backup_copy_off')) return;
  const where = live.backupCopy?.where;
  ask({
    title: 'Stop copying backups?',
    body: `Nothing more is sent to ${where}. The copies already there stay, and are yours to delete.`,
    command: 'cirrusux-helper copy-off',
    undoNote: 'Fill in the place again to go on.',
    confirmLabel: 'Stop copying',
    changelog: 'Stopped copying backups to a second place',
    run: () => {
      if (mode.live) return void sendAction({ action: 'backup_copy_off' }, 'Stopped copying backups');
      live.backupCopy = null;
    },
  });
}

export function confirmCopyNow(): void {
  if (offline('backup_copy_now')) return;
  ask({
    title: 'Copy the backups now?',
    body: `Sends the ones that aren't on ${live.backupCopy?.where} yet. The first time can take hours.`,
    command: 'cirrusux-helper copy-now',
    confirmLabel: 'Copy now',
    changelog: 'Started copying the backups',
    run: () => {
      if (mode.live) return void sendAction({ action: 'backup_copy_now' }, 'Started copying the backups');
      if (live.backupCopy) live.backupCopy.last = { end: now(), ok: true, copied: 1, bytes: 2e9, kept: 1 };
    },
  });
}

/** Starts a check, or a restore when app is given. done: it was sent. */
export function confirmOpen(file: string, key: string, app: { id: string; name: string } | null, done: () => void): void {
  const action = app ? 'app_restore' : 'backup_check';
  if (offline(action)) return;
  const label = app ? `Started restoring ${app.name}` : 'Started checking a backup';
  ask({
    title: app ? `Restore ${app.name}?` : 'Check this backup?',
    body: app
      ? `Its files go back to how they were in ${file}. What changed since is gone from ${app.name}, which stops for a while.`
      : `${mode.server} opens ${file} with your key and reads all of it. Nothing is changed.`,
    will: app ? ['The files it has now are kept in the archive.', `If ${app.name} doesn't start with the old files, the current ones come back.`] : undefined,
    command: `cirrusux-helper backup-open (${app ? `restore ${app.id}` : 'check'})`,
    undoNote: app ? 'Its files from before are on the Storage page, under Archive.' : undefined,
    danger: !!app,
    confirmLabel: app ? 'Restore' : 'Check',
    changelog: label,
    run: () => {
      if (mode.live) {
        void sendAction({ action, args: app ? { app: app.id, file } : { file }, secret: key }, label);
      } else {
        store.jobs.unshift({ id: Math.random().toString(16).slice(2, 10), action: app ? 'restore' : 'backup-check', app: app?.id ?? 'backup', name: app?.name ?? file, state: 'done', step: app ? `${app.name} is restored` : 'Your key opens it, and all of it can be read', started: now(), finished: now() });
        toast(`Demo: nothing was opened.${d3()}`, 'info');
      }
      done();
    },
  });
}
