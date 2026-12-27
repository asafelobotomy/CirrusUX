<script lang="ts">
  // Repositories, kept by the gateway and browsed here. #/git lists them;
  // #/git/<name>/... shows one, #/git/-/errors what an error code means.
  import { onMount } from 'svelte';
  import Button from '../lib/components/Button.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import { ui } from '../lib/state/ui.svelte';
  import { can, mode } from '../lib/api.svelte';
  import { parseGitRoute } from '../lib/git/diff';
  import { listRepos, type RepoSummary } from '../lib/git/api';
  import { activity, loadActivity, today } from '../lib/git/activity.svelte';
  import { loadAllBuilds } from '../lib/git/allBuilds.svelte';
  import { countWords, figures, plural, span } from '../lib/git/people';
  import { gitData } from '../lib/git/state.svelte';
  import { codeHref, codeRoute } from '../lib/git/codes';
  import CodeText from '../lib/git/CodeText.svelte';
  import CommitCalendar from '../lib/git/CommitCalendar.svelte';
  import ErrorCodes from '../lib/git/ErrorCodes.svelte';
  import NewRepoDialog from '../lib/git/NewRepoDialog.svelte';
  import ImportGitHub from '../lib/git/ImportGitHub.svelte';
  import ProfileStrip from '../lib/git/ProfileStrip.svelte';
  import RepoList from '../lib/git/RepoList.svelte';
  import RepoView from '../lib/git/RepoView.svelte';
  import Search from '../lib/git/Search.svelte';
  import Tokens from '../lib/git/Tokens.svelte';
  import AurKey from '../lib/git/AurKey.svelte';
  import SigningKeys from '../lib/git/SigningKeys.svelte';
  import Trash from '../lib/git/Trash.svelte';
  import { Download, Info, Plus } from '../lib/icons';

  const code = $derived(codeRoute(ui.sub));
  const route = $derived(parseGitRoute(ui.sub));
  const front = $derived(mode.git && code === null && !route.repo);
  let dialog = $state<'create' | 'import' | null>(null);
  let many = $state(false);
  let list = $state<RepoSummary[] | null>(null);
  let error = $state('');

  $effect(() => {
    void gitData.v;
    if (!front) return;
    listRepos().then((l) => ((list = l), (error = '')), (e: Error) => (error = e.message));
    void loadActivity();
    void loadAllBuilds();
  });
  // A build can finish while the page is open.
  onMount(() => {
    const t = setInterval(() => front && document.visibilityState === 'visible' && void loadAllBuilds(), 30_000);
    return () => clearInterval(t);
  });

  const everyone = $derived(activity.data ? figures(activity.data.days, span(today()).from, today(), today(), false) : null);
  const mine = $derived(activity.data ? figures(activity.data.days, span(today()).from, today(), today(), true) : null);
  const title = $derived(
    !list ? 'Repositories' : countWords(list.length, 'repository', 'repositories') + (list.length === 0 ? ' yet' : everyone?.year ? `, ${plural(everyone.year, 'commit')} this year` : ''),
  );
</script>

{#if code !== null}
  <ErrorCodes {code} />
{:else if !mode.git}
  <PageHead title="Git hosting is off">Set <code>CIRRUS_GIT=1</code> in the gateway's settings to keep repositories here (docs/GIT.md).</PageHead>
{:else if route.repo}
  {#key route.repo}<RepoView {route} />{/key}
{:else}
  <div class="c-page">
    <PageHead {title} lede={mode.setup === 'split' ? `Builds run when ${mode.server} is awake.` : undefined}>
      {#snippet actions()}
        <Button onclick={() => (dialog = 'import')}>{#snippet icon()}<Download />{/snippet}Import</Button>
        <Button variant="primary" onclick={() => (dialog = 'create')}>{#snippet icon()}<Plus />{/snippet}New repository</Button>
      {/snippet}
    </PageHead>
    {#if mode.gitNoSandbox}
      <p class="c-warn">Git runs without its sandbox: {mode.gitNoSandbox}. See docs/GIT.md.</p>
    {/if}
    {#if activity.data && mine}
      <ProfileStrip f={mine} />
      {#if list?.some((r) => !r.empty)}<CommitCalendar data={activity.data} />{/if}
    {:else if activity.error}
      <p class="c-warn">Couldn't count commits: <CodeText text={activity.error} /></p>
    {/if}
    {#if mode.live && list?.some((r) => !r.empty)}<Search />{/if}
    <RepoList {list} {error} />
    <Tokens />
    {#if can('code', 'all')}<SigningKeys /><AurKey />{/if}
    <Trash />
    <p class="c-note"><Info /><span>Got a code such as <code>CG-301</code>? <a href={codeHref()}>Error codes</a> says what to do.</span></p>
  </div>
{/if}

<NewRepoDialog bind:kind={dialog} onmany={() => (many = true)} />
<ImportGitHub bind:open={many} />
