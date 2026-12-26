// Every repository's builds and pipelines, for the Builds page, the
// repositories' badges and what waits for a wake on Home.
import { listAllBuilds, listPipelines } from './api';
import type { BuildRun, Pipeline } from './builds';

export const allBuilds = $state<{ runs: (BuildRun & { at: Date })[]; pipelines: Pipeline[]; secrets: Record<string, string[]>; loaded: boolean; error: string }>({
  runs: [], pipelines: [], secrets: {}, loaded: false, error: '',
});

export async function loadAllBuilds(): Promise<void> {
  try {
    allBuilds.runs = (await listAllBuilds()).map((r) => ({ ...r, at: new Date(r.created) }));
    allBuilds.error = '';
    allBuilds.loaded = true;
  } catch (e) {
    allBuilds.error = (e as Error).message;
  }
}

export async function loadPipelines(): Promise<void> {
  try {
    const p = await listPipelines();
    allBuilds.pipelines = p.pipelines;
    allBuilds.secrets = p.secrets;
  } catch (e) {
    allBuilds.error = (e as Error).message;
  }
}

/** The newest build of a repository. */
export const lastBuild = (repo: string) => allBuilds.runs.find((r) => r.repo === repo);
