// The encrypted copies of a password manager (internal/passwords): what the
// server says about them, and the actions. Counts and times only; the vaults'
// names come just while they are chosen (signin.svelte.ts).
import { live } from '../state/live.svelte';
import { ask } from '../state/ui.svelte';
import { offline, sendAction } from '../state/send';
import { mode } from '../api.svelte';
import { now } from '../time.svelte';
import type { PasswordCopies } from './passwordsWire';

export function confirmPasswordsSet(token: string, saved: () => void): void {
  if (offline('passwords_set')) return;
  ask({
    title: 'Copy Proton Pass to this server?',
    body: `${mode.server} reads the vaults this token reaches before each backup, starting now. It changes nothing in Proton Pass. Someone who takes over ${mode.server} could use the token to read them too.`,
    will: [`${mode.server} downloads Proton's own tool from proton.me.`, 'The token is saved encrypted, and each copy is locked with your backup key.'],
    command: 'cirrusux-helper passwords-set',
    undoNote: 'Stop at any time, here or by deleting the token in Proton Pass.',
    confirmLabel: 'Save and copy',
    changelog: 'Set Proton Pass to be copied to the server',
    run: () => {
      if (mode.live) {
        void sendAction({ action: 'passwords_set', secret: token }, 'Set Proton Pass to be copied to the server').then((c) => { if (c?.state === 'done') saved(); });
        return;
      }
      const last = { end: now(), ok: true, items: 214, vaults: 3, bytes: 2.4e6 };
      live.passwords = { on: true, copies: (live.passwords?.copies ?? 0) + 1, last, good: last } satisfies PasswordCopies;
      saved();
    },
  });
}

export function confirmPasswordsOff(): void {
  if (offline('passwords_off')) return;
  ask({
    title: 'Stop copying Proton Pass?',
    body: `${mode.server} deletes its token. The copies it has stay. Delete the token in Proton Pass too.`,
    command: 'cirrusux-helper passwords-off',
    undoNote: 'Set it up again to go on.',
    confirmLabel: 'Stop copying',
    changelog: 'Stopped copying Proton Pass',
    run: () => {
      if (mode.live) return void sendAction({ action: 'passwords_off' }, 'Stopped copying Proton Pass');
      live.passwords = { on: false, copies: live.passwords?.copies ?? 0, last: null, good: null };
    },
  });
}

export function confirmPasswordsNow(): void {
  if (offline('passwords_now')) return;
  ask({
    title: 'Copy Proton Pass now?',
    body: `${mode.server} makes a new encrypted copy. The earlier ones stay.`,
    command: 'cirrusux-helper passwords-now',
    confirmLabel: 'Copy now',
    changelog: 'Started copying Proton Pass',
    run: () => {
      if (mode.live) return void sendAction({ action: 'passwords_now' }, 'Started copying Proton Pass');
      if (live.passwords?.last) live.passwords = { ...live.passwords, copies: live.passwords.copies + 1, last: { ...live.passwords.last, end: now() } };
    },
  });
}
