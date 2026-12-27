// Confirmations for Git hosting's changes. They run on the gateway, so
// they work while the server sleeps, and each says how to undo it.
import { ask, toast, type Confirm } from '../state/ui.svelte';
import { sendAction, type ActionReq } from '../state/actions';
import { mode } from '../api.svelte';
import { place, pullWords, ruleWords } from './mirror';
import { mergeHow } from './pulls';

type Args = Record<string, string>;
type Copy = Pick<Confirm, 'title' | 'body' | 'confirmLabel' | 'changelog'> & { undo?: string; danger?: boolean; typed?: string };

const short = (ref: string) => ref.replace(/^refs\/(heads|tags)\//, '');
const trashName = (id: string) => id.replace(/-\d{8}-\d{6}(-\d+)?$/, '');

const COPY: Record<string, (a: Args) => Copy> = {
  git_create: (a) => ({
    title: `Create repository ${a.name}?`, body: 'An empty repository to push to.', confirmLabel: 'Create',
    changelog: `Created repository ${a.name}`, undo: 'Delete it (it goes to Deleted repositories)',
  }),
  git_import: (a) => ({
    title: `Import ${a.name}?`,
    body: `Copies ${a.url.replace(/\/\/[^/@]+@/, '//')} once. It doesn't stay in sync.`,
    confirmLabel: 'Import', changelog: `Imported ${a.name}`, undo: 'Delete it (it goes to Deleted repositories)',
  }),
  git_import_github: (a) => ({
    title: `Import ${a.name} from GitHub?`,
    body: `Copies ${a.url} once, signing in with the GitHub token if one is set.` + (a.copy === 'on' ? ' Also sets it as the place this repository is copied to.' : " It doesn't stay in sync."),
    confirmLabel: 'Import', changelog: `Imported ${a.name}`, undo: 'Delete it (it goes to Deleted repositories)',
  }),
  git_rename: (a) => ({
    title: `Rename ${a.name} to ${a.to}?`, body: `The old address stops working. Point your clones at the new one with git remote set-url.`,
    confirmLabel: 'Rename', changelog: `Renamed repository ${a.name} to ${a.to}`, undo: `Rename it back to ${a.name}`,
  }),
  git_delete: (a) => ({
    title: `Delete repository ${a.name}?`, body: 'You can restore it from Deleted repositories.',
    confirmLabel: 'Delete', danger: true, changelog: `Deleted repository ${a.name}`, undo: 'Restore it',
  }),
  git_restore: (a) => ({
    title: `Restore ${trashName(a.trash)}?`, body: 'It comes back under its old name.', confirmLabel: 'Restore',
    changelog: `Restored repository ${trashName(a.trash)}`, undo: 'Delete it again',
  }),
  git_purge: (a) => ({
    title: `Delete ${trashName(a.trash)} for good?`, body: 'Deletes its files and history. This can\'t be undone.',
    confirmLabel: 'Delete for good', danger: true, typed: trashName(a.trash), changelog: `Deleted ${trashName(a.trash)} for good`,
  }),
  git_trash_empty: (a) => ({
    title: `Delete old repositories for good?`, body: `Those deleted more than ${a.days} days ago go, with their history, releases and pull requests. This can't be undone.`,
    confirmLabel: 'Delete for good', danger: true, changelog: `Deleted for good the repositories that were deleted more than ${a.days} days ago`,
  }),
  git_links: (a) => {
    const rules = (a.links ?? '').split(' ').filter(Boolean).map((r) => r.split('=')[0]);
    return {
      title: `Change the link rules of ${a.name}?`,
      body: rules.length ? `In commit messages and to-dos of ${a.name}, words that start with ${rules.join(', ')} and end in a number become links. No commit is changed.` : `Only #12 stays a link, to pull request 12. No commit is changed.`,
      confirmLabel: 'Save', changelog: rules.length ? `Set ${rules.length} link rules in ${a.name}` : `Removed the link rules of ${a.name}`, undo: 'Put the old rules back',
    };
  },
  git_push_rules: (a) => {
    const parts = [a.secrets === 'off' ? "keys and tokens aren't looked for" : 'keys and tokens are refused'];
    if (Number(a.max_file) > 0) parts.push(`no file over ${a.max_file} MiB`);
    if (a.blocked) parts.push(`no files named ${a.blocked.split(' ').join(', ')}`);
    return {
      title: `Change the push rules of ${a.name}?`,
      body: `From the next push: ${parts.join('; ')}.` + (a.secrets === 'off' ? ' A key pushed by mistake will be kept in the history.' : ''),
      confirmLabel: 'Save', changelog: `Push rules in ${a.name}: ${parts.join('; ')}`, undo: 'Put the old rules back',
    };
  },
  git_check: (a) => ({
    title: `Check ${a.name} now?`, body: 'Looks for damage, and tidies the repository if there is none. Pushes and clones still work. Large ones take minutes.',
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
      body: `From now on, by a push: ${words}.` + (loosens ? ' A branch or tag rewritten here is no longer copied to GitHub.' : ''),
      confirmLabel: 'Save', changelog: `Protection in ${a.name}: ${words}`, undo: 'Put the old protection back',
    };
  },
  git_branch_delete: (a) => ({
    title: `Delete branch ${a.branch}?`, body: `You can undo this in Activity for 30 days.`,
    confirmLabel: 'Delete branch', danger: true, changelog: `Deleted branch ${a.branch} from ${a.name}`, undo: 'Put the branch back',
  }),
  git_tag_delete: (a) => ({
    title: `Delete tag ${a.tag}?`, body: `You can undo this in Activity for 30 days.`,
    confirmLabel: 'Delete tag', danger: true, changelog: `Deleted tag ${a.tag} from ${a.name}`, undo: 'Put the tag back',
  }),
  git_branch_create: (a) => ({
    title: `Create branch ${a.branch}?`, body: `At the newest commit of ${a.ref || 'the default branch'}.`,
    confirmLabel: 'Create branch', changelog: `Made branch ${a.branch} in ${a.name}`, undo: 'Delete the branch',
  }),
  git_revert: (a) => ({
    title: `Revert ${a.sha.slice(0, 8)} on ${a.branch}?`, body: `Adds a commit to ${a.branch} that takes back what this one did. No history is lost. Builds start as for a push.`,
    confirmLabel: 'Revert', changelog: `Took back commit ${a.sha.slice(0, 8)} on ${a.branch} of ${a.name}`, undo: 'Revert the new commit',
  }),
  git_rebase: (a) => ({
    title: `Rebase ${a.branch} onto ${a.ref}?`,
    body: `Replays the commits of ${a.branch} on top of ${a.ref} and replaces the old ones. Clones of ${a.branch} must then be reset or cloned again. Activity keeps the old commit's id.`,
    confirmLabel: 'Rebase', danger: true, changelog: `Rebased ${a.branch} of ${a.name} onto ${a.ref}`,
  }),
  git_tag_create: (a) => ({
    title: `Create tag ${a.tag}?`, body: `At the newest commit of ${a.ref || 'the default branch'}. Pipelines that list it start, if builds on push are on.`,
    confirmLabel: 'Create tag', changelog: `Made the tag ${a.tag} in ${a.name}`, undo: 'Delete the tag',
  }),
  git_release_delete: (a) => ({
    title: `Delete the release ${a.tag}?`, body: `Deletes its notes and files. The tag and any copy on GitHub stay. You can undo this in Activity for 30 days.`,
    confirmLabel: 'Delete release', danger: true, changelog: `Deleted the release ${a.tag} of ${a.name}`, undo: 'Put the release back',
  }),
  git_release_restore: (a) => ({
    title: `Put back the release ${a.tag}?`, body: `It comes back to ${a.name} with its files.`, confirmLabel: 'Put back',
    changelog: `Put back the release ${a.tag} of ${a.name}`, undo: 'Delete it again',
  }),
  git_release_file_delete: (a) => ({
    title: `Delete ${a.file}?`, body: `From the release ${a.tag}. You can undo this in Activity for 30 days.`,
    confirmLabel: 'Delete file', danger: true, changelog: `Deleted ${a.file} from the release ${a.tag} of ${a.name}`, undo: 'Put the file back',
  }),
  git_release_file_restore: (a) => ({
    title: `Put back ${a.file}?`, body: `It comes back to the release ${a.tag}.`, confirmLabel: 'Put back',
    changelog: `Put back ${a.file} in the release ${a.tag} of ${a.name}`, undo: 'Delete it again',
  }),
  git_aur_submit: (a) => ({
    title: `Submit ${a.package} to the AUR?`, body: `Pushes one commit to aur.archlinux.org, for everyone to install. It can't be taken back, only followed by another version.`,
    confirmLabel: 'Submit', danger: true, changelog: `Submitted ${a.package} to the AUR, from the release ${a.tag} of ${a.name}`,
  }),
  git_ref_restore: (a) => ({
    title: `Restore ${short(a.ref)} in ${a.name}?`, body: `Points ${short(a.ref)} at the commit it had before it was deleted.`,
    confirmLabel: 'Restore', changelog: `Restored ${short(a.ref)} in ${a.name}`, undo: 'Delete it again',
  }),
  git_build_settings: (a) => {
    if (a.require) {
      const on = a.require === 'yes';
      return {
        title: on ? `Require passing builds in ${a.name}?` : `Stop requiring passing builds in ${a.name}?`,
        body: on ? "Pushes to the default branch are refused until the commit's builds pass. Push to another branch first. Commits brought in from GitHub are still allowed." : 'The default branch then takes any commit.',
        confirmLabel: 'Save',
        changelog: `For ${a.name}: the default branch ${on ? 'only takes commits that passed' : 'takes any commit'}`,
        undo: 'Put the old setting back',
      };
    }
    const when = [a.on_push === 'yes' ? 'on push' : '', a.on_schedule === 'yes' ? 'at the times its pipelines list' : ''].filter(Boolean).join(' and ');
    const wake = a.wake === 'yes' ? ', waking the server if it sleeps' : '';
    const tags = a.tag_from ? ` A new version in ${a.tag_from} on the default branch tags that commit v<version>.` : '';
    if (!when && tags) {
      return { title: `Tag releases of ${a.name} from ${a.tag_from}?`, body: tags.trim() + ' No builds start by themselves.', confirmLabel: 'Save', changelog: `For ${a.name}: no builds by themselves; tag a release when a push changes the version in ${a.tag_from}`, undo: 'Put it back' };
    }
    return {
      title: when ? `Build ${a.name} ${when}?` : `Stop building ${a.name} by itself?`,
      body: when
        ? `Builds start ${when} without asking, ${a.wake === 'yes' ? 'waking the server if needed' : 'once the server is awake'}. They never get secrets.${tags}`
        : 'You then start every build by hand.',
      confirmLabel: 'Save',
      changelog: when ? `Run builds of ${a.name} ${when}${wake || ', once the server is awake'}${a.tag_from ? `; tag a release when a push changes the version in ${a.tag_from}` : ''}` : `Stopped running builds of ${a.name} by themselves`,
      undo: 'Put the old setting back',
    };
  },
  git_pull_merge: (a) => {
    const how = { merge: 'with a merge commit', squash: 'as one squashed commit', forward: 'by moving the branch forward' }[a.method] ?? '';
    return {
      title: `Merge pull request #${a.number} ${how}?`,
      body: 'This also starts what a push would: builds, a release tag and the copy to GitHub.',
      confirmLabel: 'Merge', changelog: `Merged pull request ${a.number} of ${a.name} ${how}`,
      undo: 'Put the branch back, while nothing has been pushed on top or copied to GitHub',
    };
  },
  git_pull_wait: (a) => {
    const how = mergeHow(a.method);
    return {
      title: `Merge pull request #${a.number} once its builds pass?`,
      body: `The merged result is built first. If every build passes, it merges ${how} without asking again. If one fails, nothing changes. A new push restarts the builds.`,
      confirmLabel: 'Merge when builds pass', changelog: `Set pull request ${a.number} of ${a.name} to merge ${how} once its builds pass`,
      undo: 'Stop waiting. Once it has merged, undo the merge instead',
    };
  },
  git_pull_unwait: (a) => ({
    title: `Stop pull request #${a.number} waiting to merge?`,
    body: 'It stays open. Running builds carry on.',
    confirmLabel: 'Stop waiting', changelog: `Stopped pull request ${a.number} of ${a.name} waiting to merge`,
  }),
  git_pull_unmerge: (a) => ({
    title: `Undo the merge of pull request #${a.number}?`,
    body: "The branch goes back and the pull request reopens. Only possible while the merge is the newest commit and isn't on GitHub yet.",
    confirmLabel: 'Undo merge', changelog: `Undid the merge of pull request ${a.number} of ${a.name}`,
  }),
  git_mirror: (a) => ({
    title: a.url ? `Copy ${a.name} to ${place(a.url)}?` : `Stop copying ${a.name}?`,
    body: a.url
      ? `Pushes to ${a.url} ${ruleWords(a.mode ?? '', Number(a.hours))}, without asking again. Nothing there is overwritten or deleted.${pullWords(a.pull)}${a.report === 'yes' ? ' How its builds end shows on GitHub, to everyone who can see the repository there.' : ''}`
      : "What's there stays there. This repository's own token, if set, is deleted.",
    confirmLabel: 'Save',
    changelog: a.url ? `Copy ${a.name} to ${a.url} ${ruleWords(a.mode ?? '', Number(a.hours))}` : `Stopped copying ${a.name} elsewhere`,
    undo: 'Put the old setting back',
  }),
  git_mirror_default: (a) => ({
    title: 'Change how repositories are copied to GitHub?',
    body: `Repositories with a GitHub address and no rule of their own are copied ${ruleWords(a.mode ?? 'off', Number(a.hours))}.`,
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
      const wait = req.action === 'git_import' || req.action === 'git_check' ? 31 * 60_000 : req.action === 'git_aur_submit' ? 12 * 60_000 : 3 * 60_000;
      void sendAction(full, c.changelog, false, { where: 'the gateway', waitMs: wait }).then((cmd) => {
        if (cmd?.state === 'done') onDone?.();
      });
    },
  });
}
