<script lang="ts">
  // One build: its steps and its log, followed live while it runs.
  import CodeText from './CodeText.svelte';
  import BuildBadge from './BuildBadge.svelte';
  import PageHead from '../components/PageHead.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import BuildIcon from './BuildIcon.svelte';
  import { artifactsUrl, getBuild, getBuildLog, getBuildKey, recordUrl, type BuildKey } from './api';
  import { gitHref } from './diff';
  import { failedStep, isOver, pipelineFile, splitLog, startedBy, stateText, stillChanging, took, type BuildRun } from './builds';
  import { confirmAgain, confirmCancel } from './run';
  import TestResults from './TestResults.svelte';
  import { askAssistant } from '../state/assistant.svelte';
  import { plural } from './people';
  import { fmtBytes } from '../format';
  import { mode } from '../api.svelte';
  import { fmtAgo, fmtDayTime, now } from '../time.svelte';
  import { Download, GitCommit, Info, RotateCcw, Sparkles, Square } from '../icons';

  let { repo, id, mayChange }: { repo: string; id: string; mayChange: boolean } = $props();

  let b = $state<BuildRun | null>(null);
  let log = $state('');
  let error = $state('');
  let key = $state<BuildKey | null>(null);
  let next = 0;
  let pre: HTMLDivElement | undefined = $state();
  /** The step whose log is shown; null follows the build. */
  let picked = $state<number | null>(null);
  let follow = true;

  async function load(want: string) {
    try {
      const got = await getBuild(want);
      // A build is shown only under its own repository's address.
      if (got.repo !== repo) throw new Error("There's no such build in " + repo);
      if (want !== id) return;
      b = got;
      if (got.logSize > next) {
        const l = await getBuildLog(want, next);
        if (want !== id) return;
        log += l.text;
        next = l.next;
      }
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => {
    const want = id;
    b = null;
    log = '';
    next = 0;
    picked = null;
    void load(want);
  });
  // Until the build is over, its whole log is here and the files it kept
  // have arrived, look again.
  $effect(() => {
    if (!b || !stillChanging(b, next, new Date())) return;
    const t = setTimeout(() => load(id), 2000);
    return () => clearTimeout(t);
  });
  // Keep the end of the log in view, unless you scrolled up to read.
  $effect(() => {
    void lines;
    if (pre && follow) pre.scrollTop = pre.scrollHeight;
  });
  const onScroll = () => {
    if (pre) follow = pre.scrollHeight - pre.scrollTop - pre.clientHeight < 40;
  };


  const failed = $derived(b ? failedStep(b) : -1);
  const doing = $derived(b?.steps.findIndex((s) => s.state === 'running') ?? -1);
  const parts = $derived(splitLog(log));
  // The failed step, else the running one, else the last with something to read.
  const shown = $derived(picked ?? (failed >= 0 ? failed : doing >= 0 ? doing : Math.max(0, (parts.at(-1)?.step ?? 1) - 1)));
  // What comes before the first step belongs with it.
  const lines = $derived(parts.filter((p) => p.step === shown + 1 || (p.step === 0 && (shown === 0 || !parts.some((x) => x.step)))).flatMap((p) => p.lines));
  const step = $derived(b?.steps[shown]);

  const title = $derived.by(() => {
    if (!b) return 'Build';
    if (b.state === 'failed') return failed >= 0 ? `The ${b.steps[failed].name} step failed` : 'The build failed';
    if (b.state === 'running') return doing >= 0 ? `Running the ${b.steps[doing].name} step` : 'The build is starting';
    return { passed: b.steps.some((s) => s.state === 'failed') ? 'The build passed' : 'Every step passed', queued: `Waiting for ${mode.server}`, cancelled: 'The build was cancelled' }[b.state];
  });

  function download() {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([log], { type: 'text/plain' }));
    a.download = `${repo}-${b!.commit.slice(0, 8)}-build.log`;
    a.click();
    URL.revokeObjectURL(a.href);
  }
  const explain = () =>
    askAssistant(`Explain why the ${step!.name} step of a build of ${repo} ${step!.state === 'failed' ? 'failed' : 'printed this'}, and what to do about it.\n\n${lines.slice(-80).map((l) => l.text).join('\n')}`);
</script>

{#if error && !b}
  <div class="c-page"><PageHead title="Couldn't open this build"><CodeText text={error} /></PageHead><div><Button onclick={() => (location.hash = gitHref({ repo, tab: 'builds' }))}>All builds of {repo}</Button></div></div>
{:else if !b}
  <p class="muted">Loading…</p>
{:else}
  <div class="c-page">
    <PageHead {title}>
      “{b.subject || 'Build'}” on <code>{b.ref}</code>, {fmtAgo(new Date(b.created))}.
      {#snippet actions()}
        {#if !isOver(b!.state)}{#if mayChange}<Button variant="danger" onclick={() => confirmCancel(b!, (n) => (b = n))}>{#snippet icon()}<Square />{/snippet}{b!.state === 'queued' ? 'Cancel…' : 'Stop it…'}</Button>{/if}
        {:else if mayChange}<Button variant="primary" onclick={() => confirmAgain(b!)}>{#snippet icon()}<RotateCcw />{/snippet}Run again…</Button>{/if}
        <Button onclick={() => (location.hash = gitHref({ repo, tab: 'commit', sha: b!.commit }))}>{#snippet icon()}<GitCommit />{/snippet}View commit</Button>
      {/snippet}
    </PageHead>

    <Card>
      <dl class="facts">
        <div><dt>Repository</dt><dd><code>{repo}</code></dd></div>
        <div><dt>{b.tag ? 'Tag' : 'Branch'}</dt><dd><code>{b.ref}</code></dd></div>
        <div><dt>Commit</dt><dd><code>{b.commit.slice(0, 8)}</code></dd></div>
        <div><dt>Started</dt><dd title={fmtDayTime(new Date(b.created))}>{startedBy(b).replace(/^started /, '').replace(/^./, (c) => c.toUpperCase())}</dd></div>
        <div><dt>Pipeline</dt><dd><code>{pipelineFile(b.file ?? '')}</code></dd></div>
        <div><dt>{isOver(b.state) ? 'Took' : 'Running for'}</dt><dd>{took(b.started, b.finished, now()) || 'Not started'}</dd></div>
      </dl>
    </Card>
    {#if b.error && failed < 0}<p class="c-warn c-wrap"><CodeText text={b.error} /></p>{/if}

    <div class="two">
      <Card>
        <h2 class="c-eyebrow">Steps</h2>
        <ol class="steps">
          {#each b.steps as s, i (s.name)}
            <li><button class:on={i === shown} aria-current={i === shown ? 'step' : undefined} onclick={() => { picked = i; follow = true; }}>
              <BuildIcon state={s.state} size={17} />
              <span class="c-item"><code>{s.name}</code><span>{s.image}{s.tries ? ` · ${s.tries} tries` : ''} · {s.exit !== undefined ? `exit ${s.exit}` : s.state === 'skipped' ? 'not run' : stateText(s.state).toLowerCase()}</span></span>
              <span class="muted c-small nw">{took(s.started, s.finished, now())}</span>
            </button></li>
          {/each}
        </ol>
        {#if b.state === 'failed' && failed >= 0 && failed < b.steps.length - 1}<p class="c-note"><Info />After a failure, only steps marked always and the same matrix still run.</p>{/if}
      </Card>

      <Card>
        <div class="c-between">
          <h2 class="what"><code>{step?.name ?? 'Log'}</code>{#if step && isOver(step.state) && step.state !== 'skipped'}<BuildBadge state={step.state as BuildRun['state']} />{:else if step}<span class="muted c-small">{stateText(step.state)}</span>{/if}</h2>
          <div class="c-row">
            {#if step && lines.length && (mode.assistant.enabled || !mode.live)}<Button size="sm" onclick={explain}>{#snippet icon()}<Sparkles />{/snippet}Explain</Button>{/if}
            <Button size="sm" variant="ghost" label="Download log" disabled={!log} onclick={download}>{#snippet icon()}<Download />{/snippet}</Button>
          </div>
        </div>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="log" bind:this={pre} onscroll={onScroll} tabindex="0" role="region" aria-label="Build log">
          {#each lines as l (l.n)}<div class={l.tone}><span class="n" aria-hidden="true">{l.n}</span><span class="t">{l.text || ' '}</span></div>
          {:else}<p class="muted">{b.state === 'queued' ? `Starts when ${mode.server} is awake and free.` : step?.state === 'skipped' ? 'Skipped.' : 'No output yet.'}</p>{/each}
        </div>
      </Card>
    </div>

    {#if b.reports}<TestResults reports={b.reports} compared={b.compared} />{/if}

    {#if b.artifacts || b.record || b.release || b.pull}
      <Card title="Files">
        <ul class="c-list">
          {#if b.artifacts}
            <li><div class="c-item"><span>{plural(b.artifacts.files, 'file')} kept</span><span>{fmtBytes(b.artifacts.bytes, false, true)} packed{b.artifactsReady ? '' : ` · on the way from ${mode.server}`}</span></div>
              {#if b.artifactsReady && mode.live}<Button size="sm" variant="ghost" label="Download" aria-label="Download the files" onclick={() => (location.href = artifactsUrl(id))}>{#snippet icon()}<Download />{/snippet}</Button>{/if}</li>
          {/if}
          {#if b.record}
            <li><div class="c-item"><span>Signed record</span><span>Proves what was built, from which commit. To check a file, see docs/BUILDS.md.</span></div>
              <div class="c-end">
                {#if mode.live}<Button size="sm" variant="ghost" onclick={() => (location.href = recordUrl(id))}>Record</Button><Button size="sm" variant="ghost" onclick={() => (location.href = recordUrl(id, true))}>Signature</Button>{/if}
                <Button size="sm" onclick={() => getBuildKey().then((k) => (key = key ? null : k), () => {})}>{key ? 'Hide the key' : 'Show the key'}</Button>
              </div></li>
          {/if}
          {#if b.release}
            {#if b.release.id}<li><div class="c-item"><a href={gitHref({ repo, tab: 'releases' })}>The release {b.ref}</a><span>{b.release.kept ? `${plural(b.release.kept, 'file')} added` : 'No new files'}{#if b.release.url} · <a href={b.release.url} rel="noreferrer noopener" target="_blank">also on GitHub</a>{/if}</span></div></li>
            {:else if b.release.url}<li><div class="c-item"><span>Published on GitHub</span><span>{plural(b.release.files ?? 0, 'file')} · <a href={b.release.url} rel="noreferrer noopener" target="_blank">{b.release.url}</a></span></div></li>{/if}
            {#if b.release.error}<li><div class="c-item"><span class="c-warn">{b.release.id ? 'The release isn\'t complete' : 'No release was made'}</span><span><CodeText text={b.release.error} /></span></div></li>{/if}
          {/if}
          {#if b.pull}
            <li><div class="c-item">
              {#if b.pull.error}<span class="c-warn">No pull request was opened</span><span><CodeText text={b.pull.error} /></span>
              {:else if b.pull.number}<a href={gitHref({ repo, tab: 'pull', pull: b.pull.number })}>Pull request {b.pull.number}</a><span>Brings in what this build changed</span>
              {:else}<span>No pull request</span><span>Nothing new to change</span>{/if}
            </div></li>
          {/if}
        </ul>
        {#if key}<CodeLine wrap label="Copy all" text={`# allowed_signers: this server's build key\n${key.allowedSigners}\n\nssh-keygen -Y verify -f allowed_signers -I ${key.signer} -n ${key.namespace} -s cirrus-build.json.sig < cirrus-build.json\nsha256sum <a file>   # and find that sum in cirrus-build.json`} />{/if}
      </Card>
    {/if}
  </div>
{/if}

<style>
  .facts { margin: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); gap: 16px; }
  .facts dt { font-size: 0.767rem; font-weight: 600; letter-spacing: 0.08em; text-transform: uppercase; color: var(--text-faint); margin-bottom: 4px; }
  .facts dd { margin: 0; overflow-wrap: anywhere; }
  .two { display: grid; grid-template-columns: 290px minmax(0, 1fr); gap: var(--space-4); align-items: start; }
  .steps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .steps button { display: flex; align-items: center; gap: 12px; width: 100%; padding: 9px 12px; text-align: left; border: 1px solid transparent; border-radius: var(--radius-sm); background: none; color: inherit; font: inherit; }
  .steps button:hover { background: var(--hover); } .steps button.on { background: var(--accent-soft); border-color: var(--border-strong); }
  .steps .c-item { flex: 1 1 0; }
  .nw { white-space: nowrap; }
  .what { display: flex; align-items: center; gap: 10px; font-size: 1.067rem; font-weight: 600; }
  .log { max-height: 66vh; min-height: 120px; overflow: auto; padding: 12px 6px; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--bg); font-family: var(--font-mono); font-size: 0.834rem; line-height: 1.6; }
  .log > div { display: flex; gap: 14px; padding: 0 8px; } .log > p { padding: 0 8px; }
  .n { flex: none; min-width: 2.6em; text-align: right; color: var(--text-faint); user-select: none; }
  .t { min-width: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .log .ok { color: var(--ok); } .log .bad { color: var(--bad); background: var(--bad-soft, color-mix(in oklab, var(--bad) 12%, transparent)); } .log .cmd .t { font-weight: 600; }
  @media (max-width: 899px) { .two { grid-template-columns: minmax(0, 1fr); } }
</style>
