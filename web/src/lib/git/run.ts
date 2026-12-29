// Starting and stopping a build, confirmed first, from any page.
import { mode } from '../api.svelte';
import { ask, toast } from '../state/ui.svelte';
import { againBuild, cancelBuild, startBuild } from './api';
import { gitHref } from './diff';
import { pipelineFile, type BuildRun } from './builds';

export function confirmRun(repo: string, ref: string, pipeline = 'build'): void {
  ask({
    title: `Build ${repo} at ${ref}?`,
    body: `${mode.server} runs ${pipelineFile(pipeline)} on the latest commit of ${ref}.`,
    will: ['Download the images its steps name', 'Run each step in a new container, with internet but not your network', 'Give steps the secrets they ask for'],
    command: `build_run repo=${repo} ref=${ref}` + (pipeline === 'build' ? '' : ` pipeline=${pipeline}`),
    undoNote: 'You can stop it on its page.',
    confirmLabel: 'Run',
    changelog: `Started a build of ${repo} (${ref})`,
    run: async () => {
      if (!mode.live) return toast('Demo: nothing was built', 'info');
      try {
        const b = await startBuild(repo, ref, pipeline);
        location.hash = gitHref({ repo, tab: 'build', build: b.id });
      } catch (e) {
        toast((e as Error).message, 'warn');
      }
    },
  });
}

/** Runs a finished build once more: the same commit, whatever its branch has moved on to. */
export function confirmAgain(b: BuildRun): void {
  const at = b.commit.slice(0, 8);
  ask({
    title: 'Run this build again?',
    body: `${mode.server} runs ${pipelineFile(b.file ?? '')} again on the same commit (${at}), not on newer ones.`,
    will: ['Give steps the secrets they ask for'],
    command: `build_run again=${b.id}`,
    undoNote: 'You can stop it on its page.',
    confirmLabel: 'Run again',
    changelog: `Started a build of ${b.repo} at ${at} (${b.ref})`,
    run: async () => {
      if (!mode.live) return toast('Demo: nothing was built', 'info');
      try {
        const next = await againBuild(b.id);
        location.hash = gitHref({ repo: next.repo, tab: 'build', build: next.id });
      } catch (e) {
        toast((e as Error).message, 'warn');
      }
    },
  });
}

export function confirmCancel(run: BuildRun, done: (b: BuildRun) => void): void {
  const waiting = run.state === 'queued';
  ask({
    title: waiting ? 'Cancel this build?' : 'Stop this build?',
    body: waiting ? "It hasn't started yet." : `${mode.server} stops the current step and skips the rest.`,
    command: `build_cancel run=${run.id}`,
    undoNote: 'You can run it again.',
    confirmLabel: waiting ? 'Cancel build' : 'Stop build',
    danger: true,
    changelog: `Cancelled the build of ${run.repo} at ${run.commit.slice(0, 8)}`,
    run: async () => {
      if (!mode.live) return toast('Demo: nothing was stopped', 'info');
      try {
        done(await cancelBuild(run.id));
        toast(waiting ? 'Build cancelled' : 'Stopping the build', 'ok');
      } catch (e) {
        toast((e as Error).message, 'warn');
      }
    },
  });
}
