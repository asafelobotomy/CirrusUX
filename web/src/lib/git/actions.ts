// Confirmations for Git hosting's changes. They run on the gateway, so
// they work while the server sleeps, and each says how to undo it.
import { ask, toast, type Confirm } from '../state/ui.svelte';
import { sendAction, type ActionReq } from '../state/actions';
import { mode } from '../api.svelte';
<<<<<<< HEAD
import { ruleWords } from './mirror';
import { mergeHow } from './pulls';
=======
import { place, pullWords, ruleWords } from './mirror';
>>>>>>> bd49351 (Git hosting: copies to any Git server, and bring-in by the clock)

type Args = Record<string, string>;
type Copy = Pick<Confirm, 'title' | 'body' | 'confirmLabel' | 'changelog'> & { undo?: string; danger?: boolean; typed?: string };

const short = (ref: string) => ref.replace(/^refs\/(heads|tags)\//, '');
const trashName = (id: string) => id.replace(/-\d{8}-\d{6}(-\d+)?$/, '');

const COPY: Record<string, (a: Args) => Copy> = {
  git_create: (a) => ({
    title: `Create repository ${a.name}?`, body: 'An empty repository you can push to.', confirmLabel: 'Create',
    changelog: `Created repository ${a.name}`, undo: 'Delete it (it goes to Deleted repositories)',
  }),
  git_import: (a) => ({
    title: `Import ${a.name}?`,
    body: `The gateway fetches ${a.url.replace(/\/\/[^/@]+@/, '//')} once, now, and keeps a copy here. Nothing syncs afterwards.`,
    confirmLabel: 'Import', changelog: `Imported ${a.name}`, undo: 'Delete it (it goes to Deleted repositories)',
  }),
  git_rename: (a) => ({
    title: `Rename ${a.name} to ${a.to}?`, body: `Clones that use the old address need \`git remote set-url\` to the new one.`,
    confirmLabel: 'Rename', changelog: `Renamed repository ${a.name} to ${a.to}`, undo: `Rename it back to ${a.name}`,
  }),
  git_delete: (a) => ({
    title: `Delete repository ${a.name}?`, body: 'It moves to Deleted repositories, where you can restore it or delete it for good.',
    confirmLabel: 'Delete', danger: true, changelog: `Deleted repository ${a.name}`, undo: 'Restore it',
  }),
  git_restore: (a) => ({
    title: `Restore ${trashName(a.trash)}?`, body: 'It comes back under its old name.', confirmLabel: 'Restore',
    changelog: `Restored repository ${trashName(a.trash)}`, undo: 'Delete it again',
  }),
  git_purge: (a) => ({
    title: `Delete ${trashName(a.trash)} for good?`, body: 'Its files and history are removed from the gateway. This can\'t be undone.',
    confirmLabel: 'Delete for good', danger: true, typed: trashName(a.trash), changelog: `Deleted ${trashName(a.trash)} for good`,
  }),
  git_trash_empty: (a) => ({
    title: `Delete for good what was deleted more than ${a.days} days ago?`, body: 'Every repository that has waited in Deleted repositories longer than that is removed from the gateway, with its history, releases and pull requests. This can\'t be undone.',
    confirmLabel: 'Delete for good', danger: true, changelog: `Deleted for good the repositories that were deleted more than ${a.days} days ago`,
  }),
  git_check: (a) => ({
    title: `Check the health of ${a.name} now?`, body: 'git reads every object of the repository and, if nothing is wrong, tidies it. Pushes and clones go on meanwhile. A large repository can take some minutes.',
    confirmLabel: 'Check', changelog: `Checked the health of ${a.name}`,
  }),
  git_describe: (a) => ({
    title: `Change the description of ${a.name}?`, body: a.description ? `New description: ${a.description}` : 'The description is cleared.',
    confirmLabel: 'Save', changelog: `Changed the description of ${a.name}`, undo: 'Put the old description back',
  }),
  git_default_branch: (a) => ({
    title: `Make ${a.branch} the default branch of ${a.name}?`, body: 'New clones check it out, and the panel shows it first.',
    confirmLabel: 'Make default', changelog: `Made ${a.branch} the default branch of ${a.name}`, undo: 'Make the old one the default again',
  }),
  git_protect: (a) => {
    const branches = { default: "the default branch can't be rewritten", all: "no branch can be rewritten", off: 'any branch can be rewritten' }[a.mode] ?? '';
    const tags = { versions: "version tags can't be moved or deleted", all: "no tag can be moved or deleted", off: 'any tag can be moved or deleted' }[a.tags ?? ''];
    const words = branches + (tags ? `; ${tags}` : '');
    const loosens = a.mode === 'off' || a.tags === 'off';
    return {
      title: `Change what pushes may do in ${a.name}?`,
      body: `From now on, by a push: ${words}.` + (loosens ? ' If the repository is copied to GitHub, a branch or tag rewritten here stops being copied, since nothing there is overwritten.' : ''),
      confirmLabel: 'Save', changelog: `Protection in ${a.name}: ${words}`, undo: 'Put the old protection back',
    };
  },
  git_branch_delete: (a) => ({
    title: `Delete branch ${a.branch}?`, body: `Its commits stay in ${a.name} for at least 30 days, so this can be undone from Activity.`,
    confirmLabel: 'Delete branch', danger: true, changelog: `Deleted branch ${a.branch} from ${a.name}`, undo: 'Put the branch back',
  }),
  git_tag_delete: (a) => ({
    title: `Delete tag ${a.tag}?`, body: `Its commit stays in ${a.name} for at least 30 days, so this can be undone from Activity.`,
    confirmLabel: 'Delete tag', danger: true, changelog: `Deleted tag ${a.tag} from ${a.name}`, undo: 'Put the tag back',
  }),
  git_tag_create: (a) => ({
    title: `Make the tag ${a.tag}?`, body: `It names the commit ${a.ref || 'the default branch'} is at now, in ${a.name}. Pipelines that list it under tags: build it, if builds on push are on.`,
    confirmLabel: 'Make the tag', changelog: `Made the tag ${a.tag} in ${a.name}`, undo: 'Delete the tag',
  }),
  git_release_delete: (a) => ({
    title: `Delete the release ${a.tag}?`, body: `Its notes and files go; the tag stays, and so does a copy on GitHub. This can be undone from Activity for 30 days.`,
    confirmLabel: 'Delete the release', danger: true, changelog: `Deleted the release ${a.tag} of ${a.name}`, undo: 'Put the release back',
  }),
  git_release_restore: (a) => ({
    title: `Put back the release ${a.tag}?`, body: `It comes back to ${a.name} with its files.`, confirmLabel: 'Put back',
    changelog: `Put back the release ${a.tag} of ${a.name}`, undo: 'Delete it again',
  }),
  git_release_file_delete: (a) => ({
    title: `Delete ${a.file}?`, body: `It goes from the release ${a.tag}. This can be undone from Activity for 30 days.`,
    confirmLabel: 'Delete the file', danger: true, changelog: `Deleted ${a.file} from the release ${a.tag} of ${a.name}`, undo: 'Put the file back',
  }),
  git_release_file_restore: (a) => ({
    title: `Put back ${a.file}?`, body: `It comes back to the release ${a.tag}.`, confirmLabel: 'Put back',
    changelog: `Put back ${a.file} in the release ${a.tag} of ${a.name}`, undo: 'Delete it again',
  }),
  git_ref_restore: (a) => ({
    title: `Restore ${short(a.ref)} in ${a.name}?`, body: `Points ${short(a.ref)} at the commit it had before it was deleted.`,
    confirmLabel: 'Restore', changelog: `Restored ${short(a.ref)} in ${a.name}`, undo: 'Delete it again',
  }),
  git_build_settings: (a) => {
    if (a.require) {
      const on = a.require === 'yes';
      return {
        title: on ? `Only let passed commits onto the default branch of ${a.name}?` : `Let any commit onto the default branch of ${a.name}?`,
        body: on ? 'A push that moves the default branch to a commit is refused until the builds of that commit have passed. Push it to another branch first. Bringing commits in from GitHub is not held back.' : 'Pushes to the default branch are no longer held back by builds.',
        confirmLabel: 'Save',
        changelog: `For ${a.name}: the default branch ${on ? 'only takes commits that passed' : 'takes any commit'}`,
        undo: 'Put the old setting back',
      };
    }
    const when = [a.on_push === 'yes' ? 'on push' : '', a.on_schedule === 'yes' ? 'at the times its pipelines list' : ''].filter(Boolean).join(' and ');
    const wake = a.wake === 'yes' ? ', waking the server if it sleeps' : '';
    const tags = a.tag_from ? ` A push that changes the version in ${a.tag_from} on the default branch tags that commit v<version>.` : '';
    if (!when && tags) {
      return { title: `Tag releases of ${a.name} from ${a.tag_from}?`, body: tags.trim() + ' No builds start by themselves.', confirmLabel: 'Save', changelog: `For ${a.name}: no builds by themselves; tag a release when a push changes the version in ${a.tag_from}`, undo: 'Put it back' };
    }
    return {
      title: when ? `Build ${a.name} ${when}?` : `Stop building ${a.name} by itself?`,
      body: when
        ? `Builds start ${when}, without asking again. They wait until the server is awake${a.wake === 'yes' ? ', and wake it if it sleeps' : ''}. These builds never get secrets.${tags}`
        : 'Builds start only when you press Run build.',
      confirmLabel: 'Save',
      changelog: when ? `Run builds of ${a.name} ${when}${wake || ', once the server is awake'}${a.tag_from ? `; tag a release when a push changes the version in ${a.tag_from}` : ''}` : `Stopped running builds of ${a.name} by themselves`,
      undo: 'Put the old setting back',
    };
  },
  git_pull_merge: (a) => {
    const how = { merge: 'with a merge commit', squash: 'as one squashed commit', forward: 'by moving the branch forward' }[a.method] ?? '';
    return {
      title: `Merge pull request #${a.number} ${how}?`,
      body: 'The branch it goes into moves now, and whatever a push to that branch starts is started: builds, a release tag, the copy to GitHub.',
      confirmLabel: 'Merge', changelog: `Merged pull request ${a.number} of ${a.name} ${how}`,
      undo: 'Put the branch back, while nothing has been pushed on top or copied to GitHub',
    };
  },
  git_pull_wait: (a) => {
    const how = mergeHow(a.method);
    return {
      title: `Merge pull request #${a.number} once its builds pass?`,
      body: `What the merge would put on the branch is made now and built first. If every build passes, the branch moves to exactly that commit, ${how}, without asking again. If one fails, nothing moves. A push to either branch in the meantime starts the builds over.`,
      confirmLabel: 'Merge when builds pass', changelog: `Set pull request ${a.number} of ${a.name} to merge ${how} once its builds pass`,
      undo: 'Stop waiting. Once it has merged, undo the merge instead',
    };
  },
  git_pull_unwait: (a) => ({
    title: `Stop pull request #${a.number} waiting to merge?`,
    body: 'It stays open and nothing is merged. Builds that are already running carry on.',
    confirmLabel: 'Stop waiting', changelog: `Stopped pull request ${a.number} of ${a.name} waiting to merge`,
  }),
  git_pull_unmerge: (a) => ({
    title: `Undo the merge of pull request #${a.number}?`,
    body: 'The branch it went into goes back to where it was, and the pull request is open again. This works only while the merge is still the newest commit there and has not been copied to GitHub.',
    confirmLabel: 'Undo the merge', changelog: `Undid the merge of pull request ${a.number} of ${a.name}`,
  }),
  git_mirror: (a) => ({
    title: a.url ? `Copy ${a.name} to ${place(a.url)}?` : `Stop copying ${a.name}?`,
    body: a.url
      ? `The gateway pushes ${a.name} to ${a.url} ${ruleWords(a.mode ?? '', Number(a.hours))}, without asking again. It never overwrites or deletes anything there: a branch that has moved on there is reported instead.${pullWords(a.pull)}`
      : 'Nothing more is sent or brought in. What the other place has stays there. This repository\'s own token, if it has one, is deleted.',
    confirmLabel: 'Save',
    changelog: a.url ? `Copy ${a.name} to ${a.url} ${ruleWords(a.mode ?? '', Number(a.hours))}` : `Stopped copying ${a.name} elsewhere`,
    undo: 'Put the old setting back',
  }),
  git_mirror_default: (a) => ({
    title: 'Change how repositories are copied to GitHub?',
    body: `Every repository that has a GitHub address and no rule of its own is copied ${ruleWords(a.mode ?? 'off', Number(a.hours))}.`,
    confirmLabel: 'Save',
    changelog: `Copy repositories to GitHub ${ruleWords(a.mode ?? 'off', Number(a.hours))}, unless a repository says otherwise`,
    undo: 'Put the old setting back',
  }),
};

/** Asks, then runs a Git change on the gateway. onDone runs after it worked. */
export function confirmGit(req: ActionReq, onDone?: () => void, o: { source?: 'assistant' } = {}): void {
  const copy = COPY[req.action];
  if (!copy) return;
  const args = req.args ?? {};
  const c = copy(args);
  ask({
    ...o,
    ...c,
    command: `${req.action} ${Object.entries(args).filter(([k]) => k !== 'confirm').map(([k, v]) => `${k}=${k === 'url' ? v.replace(/\/\/[^/@]+@/, '//') : v}`).join(' ')}`,
    run: () => {
      if (!mode.live) {
        toast(`${c.changelog} (demo: nothing changed)`, 'info');
        return;
      }
      const full = c.typed ? { ...req, args: { ...args, confirm: c.typed } } : req;
      const wait = req.action === 'git_import' || req.action === 'git_check' ? 31 * 60_000 : 3 * 60_000;
      void sendAction(full, c.changelog, false, { where: 'the gateway', waitMs: wait }).then((cmd) => {
        if (cmd?.state === 'done') onDone?.();
      });
    },
  });
}
