// Starting and stopping a build, confirmed first, from any page.
import { mode } from '../api.svelte';
import { ask, toast } from '../state/ui.svelte';
import { againBuild, cancelBuild, startBuild } from './api';
import { gitHref } from './diff';
import { pipelineFile, type BuildRun } from './builds';

export function confirmRun(repo: string, ref: string, pipeline = 'build'): void {
  ask({
    title: `Build ${repo} at ${ref}?`,
    body: `${mode.server} runs the steps in ${pipelineFile(pipeline)} from the latest commit on ${ref}.`,
    will: ['Download the images its steps name', 'Run each step in a fresh container that can reach the internet but not your network', 'Give the steps the secrets they ask for, because you started it yourself'],
    command: `build_run repo=${repo} ref=${ref}` + (pipeline === 'build' ? '' : ` pipeline=${pipeline}`),
    undoNote: 'Stop it at any time from its page.',
    confirmLabel: 'Run the build',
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
    body: `${mode.server} runs the steps in ${pipelineFile(b.file ?? '')} once more, from the same commit (${at}). To build what is on ${b.ref} now, use Run a build on the repository's page.`,
    will: ['Give the steps the secrets they ask for, because you started it yourself'],
    command: `build_run again=${b.id}`,
    undoNote: 'Stop it at any time from its page.',
    confirmLabel: 'Run it again',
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
    body: waiting ? "It hasn't started, and it won't." : `${mode.server} stops the step that is running and skips the rest.`,
    command: `build_cancel run=${run.id}`,
    undoNote: 'Run it again whenever you like.',
    confirmLabel: waiting ? 'Cancel the build' : 'Stop the build',
    danger: true,
    changelog: `Cancelled the build of ${run.repo} at ${run.commit.slice(0, 8)}`,
    run: async () => {
      if (!mode.live) return toast('Demo: nothing was stopped', 'info');
      try {
        done(await cancelBuild(run.id));
      } catch (e) {
        toast((e as Error).message, 'warn');
      }
    },
  });
}
