<script lang="ts">
  // One build: its steps and its log, followed live while it runs.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import BuildIcon from './BuildIcon.svelte';
  import { artifactsUrl, cancelBuild, getBuild, getBuildLog, getBuildKey, recordUrl, type BuildKey } from './api';
  import { gitHref } from './diff';
  import { isOver, stateText, stateTone, stillChanging, took, type BuildRun } from './builds';
  import { fmtBytes } from '../format';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo, fmtDayTime, now } from '../time.svelte';
  import { Download, Square } from '../icons';

  let { repo, id }: { repo: string; id: string } = $props();

  let b = $state<BuildRun | null>(null);
  let log = $state('');
  let error = $state('');
  let key = $state<BuildKey | null>(null);
  let next = 0;
  let pre: HTMLPreElement | undefined = $state();
  let follow = true;

  async function load(want: string) {
    try {
      const got = await getBuild(want);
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
    void log;
    if (pre && follow) pre.scrollTop = pre.scrollHeight;
  });
  const onScroll = () => {
    if (pre) follow = pre.scrollHeight - pre.scrollTop - pre.clientHeight < 40;
  };

  function cancel() {
    if (!b) return;
    const run = b;
    ask({
      title: 'Cancel this build?',
      body: run.state === 'queued' ? "It hasn't started; it won't." : `${mode.server} stops the step that is running and skips the rest.`,
      command: `build_cancel run=${run.id}`,
      confirmLabel: 'Cancel build',
      danger: true,
      changelog: `Cancelled the build of ${run.repo} at ${run.commit.slice(0, 8)}`,
      run: async () => {
        if (!mode.live) return;
        try {
          b = await cancelBuild(run.id);
        } catch (e) {
          toast((e as Error).message, 'warn');
        }
      },
    });
  }
</script>

<a class="faint gx-small back" href={gitHref({ repo, tab: 'builds' })}>All builds</a>
{#if error && !b}
  <p class="gx-warn"><CodeText text={error} /></p>
{:else if !b}
  <p class="muted">Loading…</p>
{:else}
  <Card>
    <div class="head gx-row">
      <BuildIcon state={b.state} size={20} />
      <div class="gx-grow">
        <strong>{b.subject || 'Build'}</strong>
        <span class="faint gx-small" title={fmtDayTime(new Date(b.created))}>
          {b.ref}{#if b.file} · pipeline {b.file}{/if} ·
          <a href={gitHref({ repo, tab: 'commit', sha: b.commit })}><code class="gx-mono">{b.commit.slice(0, 8)}</code></a>
          · {b.auto ? 'started by a push from' : 'started by'} {b.who} {fmtAgo(new Date(b.created))}
          {#if b.started} · {took(b.started, b.finished, now())}{/if}
        </span>
      </div>
      <Badge tone={stateTone(b.state)}>{stateText(b.state)}</Badge>
      {#if !isOver(b.state)}
        <Button size="sm" variant="danger" onclick={cancel}>{#snippet icon()}<Square />{/snippet}Cancel</Button>
      {/if}
    </div>
    {#if b.error}<p class="gx-warn gx-small err">{b.error}</p>{/if}
    <ol class="steps">
      {#each b.steps as s, i (s.name)}
        <li class="gx-row">
          <BuildIcon state={s.state} size={14} />
          <span class="gx-grow">{i + 1}. {s.name} <span class="faint gx-small">{s.image}</span></span>
          <span class="faint gx-small">
            {#if s.exit !== undefined && s.exit !== 0}exit code {s.exit} · {/if}
            {s.started ? took(s.started, s.finished, now()) : stateText(s.state)}
          </span>
        </li>
      {/each}
    </ol>
    {#if b.artifacts}
      <div class="files gx-row">
        <span class="gx-grow gx-small">
          Kept {b.artifacts.files} {b.artifacts.files === 1 ? 'file' : 'files'} ({fmtBytes(b.artifacts.bytes)} packed)
          {#if !b.artifactsReady}<span class="faint"> · on their way from {mode.server}…</span>{/if}
        </span>
        {#if b.artifactsReady}
          <Button size="sm" variant="ghost" onclick={() => (location.href = artifactsUrl(id))}>{#snippet icon()}<Download />{/snippet}Download .tar.gz</Button>
        {/if}
      </div>
    {/if}
    {#if b.record}
      <div class="files gx-row">
        <span class="gx-grow gx-small">Signed record of what was built, from which commit (docs/BUILDS.md says how to check a file against it)</span>
        <Button size="sm" variant="ghost" onclick={() => (location.href = recordUrl(id))}>{#snippet icon()}<Download />{/snippet}Record</Button>
        <Button size="sm" variant="ghost" onclick={() => (location.href = recordUrl(id, true))}>{#snippet icon()}<Download />{/snippet}Signature</Button>
        <Button size="sm" variant="ghost" onclick={() => getBuildKey().then((k) => (key = key ? null : k), () => {})}>{key ? 'Hide the key' : 'Show the key'}</Button>
      </div>
      {#if key}
        <pre class="gx-small">{`# allowed_signers: this server's build key\n${key.allowedSigners}\n\nssh-keygen -Y verify -f allowed_signers -I ${key.signer} -n ${key.namespace} -s cirrus-build.json.sig < cirrus-build.json\nsha256sum <a file>   # and find that sum in cirrus-build.json`}</pre>
      {/if}
    {/if}
    {#if b.release}
      <div class="files gx-small">
        {#if b.release.error}
          The release wasn't published on GitHub: <CodeText text={b.release.error} />
        {:else}
          Published on GitHub with {b.release.files ?? 0} {b.release.files === 1 ? 'file' : 'files'}: <a href={b.release.url} rel="noreferrer noopener" target="_blank">{b.release.url}</a>
        {/if}
      </div>
    {/if}
  </Card>

  <pre class="gx-code log" bind:this={pre} onscroll={onScroll} aria-label="Build log">{log || (b.state === 'queued' ? `Waiting for ${mode.server} to start it…` : 'No output yet.')}</pre>
{/if}

<style>
  .back { text-decoration: none; }
  .head { align-items: flex-start; }
  .err { margin: var(--space-2) 0 0; }
  .steps { list-style: none; margin: var(--space-3) 0 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .steps li { flex-wrap: nowrap; }
  .files { margin-top: var(--space-3); padding-top: var(--space-3); border-top: 1px solid var(--border); }
  .log { max-height: 70vh; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; min-height: 120px; }
</style>
