// Undoing a change to files from Activity, on whatever page it is asked.
import { ask, toast } from './ui.svelte';
import { d3, offline, sendAction, type ActionReq, type Opts } from './send';
import { baseOf, rwx } from '../files/files';

export function confirmFiles(req: ActionReq, o: Opts = {}): void {
  if (offline(req.action)) return;
  const a = req.args ?? {};
  const name = baseOf(a.file ?? '');
  const say = {
    files_move: { title: `Move ${name} back?`, body: `To ${a.to}.`, command: `${a.file} → ${a.to}`, confirmLabel: 'Move it back', done: `Moved ${name} to ${a.to}` },
    files_permit: { title: `Set the permissions of ${name} back?`, body: `To ${rwx(a.mode ?? '000')}.`, command: `chmod ${a.mode} ${a.file}`, confirmLabel: 'Set them back', done: `Set the permissions of ${name} back` },
    files_delete: { title: `Delete ${name}?`, body: 'It goes to the deleted files on the same disk, and can be put back from there.', command: a.file, confirmLabel: 'Delete', done: `Deleted ${name}` },
    files_restore: { title: `Put ${name} back?`, body: `To ${a.file}.`, command: a.file, confirmLabel: 'Put it back', done: `Put ${name} back` },
  }[req.action];
  if (!say) return toast("Can't undo that", 'warn');
  const { done, ...rest } = say;
  ask({ ...o, ...rest, body: rest.body + d3(), danger: req.action === 'files_delete', changelog: done, run: () => void sendAction(req, done) });
}
