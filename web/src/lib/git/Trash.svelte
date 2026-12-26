<script lang="ts">
  // Deleted repositories wait here: restore one, or delete it for good
  // (the only real deletion, with the name typed).
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { listTrash } from './api';
  import { confirmGit } from './actions';
  import { gitData, reload } from './state.svelte';
  import { fmtBytes } from '../format';
  import { fmtDayTime } from '../time.svelte';
  import { RotateCcw } from '../icons';
  import { can } from '../api.svelte';

  // What Delete the older ones offers to remove.
  const keepDays = 30;

  const trash = $derived.by(() => {
    void gitData.v;
    return listTrash();
  });
</script>

{#await trash then list}
  {#if list.length}
    {@const old = list.filter((t) => Date.now() - new Date(t.deletedAt).getTime() > keepDays * 86_400_000)}
    <Card title="Deleted repositories" subtitle="Kept until you delete them for good. Together they take {fmtBytes(list.reduce((n, t) => n + t.size, 0))}.">
      {#snippet actions()}{#if old.length && can('code', 'all')}<Button size="sm" variant="danger" onclick={() => confirmGit({ action: 'git_trash_empty', args: { days: String(keepDays) } }, reload)}>Delete the {old.length} older than {keepDays} days…</Button>{/if}{/snippet}
      <ul class="c-list">
        {#each list as t (t.id)}
          <li>
            <div class="c-item">
              <strong class="mono">{t.name}</strong>
              <span>Deleted {fmtDayTime(new Date(t.deletedAt))} · {fmtBytes(t.size)}</span>
            </div>
            <Button size="sm" onclick={() => confirmGit({ action: 'git_restore', args: { trash: t.id } }, reload)}>{#snippet icon()}<RotateCcw />{/snippet}Restore…</Button>
            <Button size="sm" variant="danger" onclick={() => confirmGit({ action: 'git_purge', args: { trash: t.id } }, reload)}>Delete for good…</Button>
          </li>
        {/each}
      </ul>
    </Card>
  {/if}
{:catch e}
  <Card title="Deleted repositories"><p class="c-warn"><CodeText text={e.message} /></p></Card>
{/await}

<style>
  .mono { font-family: var(--font-mono); font-size: 0.934rem; }
</style>
