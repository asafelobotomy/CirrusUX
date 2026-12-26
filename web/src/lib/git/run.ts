// Starting and stopping a build, confirmed first, from any page.
import { mode } from '../api.svelte';
import { ask, toast } from '../state/ui.svelte';
import { cancelBuild, startBuild } from './api';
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
