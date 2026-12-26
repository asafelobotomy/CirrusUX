<script lang="ts">
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { ChevronRight, CircleCheck, Inbox } from '../icons';
  import { inWords, needs, openNeed } from '../needs';
  import { ui } from '../state/ui.svelte';

  const list = $derived(needs());
  let open = $state(false);
  const brief = $derived(ui.device === 'phone' && !open);
  const words = $derived([...new Set(list.map((n) => n.short))].join(', '));
</script>

{#if !list.length}
  <Card><p class="c-note"><span class="ok"><CircleCheck size={18} /></span><span>Nothing is waiting for you.</span></p></Card>
{:else if brief}
  <button class="brief" onclick={() => (open = true)}>
    <IconTile tone="warn"><Inbox /></IconTile>
    <span class="c-item"><strong>{list.length} thing{list.length === 1 ? ' needs' : 's need'} you</strong><span>{words.charAt(0).toUpperCase() + words.slice(1)}</span></span>
    <ChevronRight size={16} />
  </button>
{:else}
  <Card title="Needs you" subtitle="{list.length === 1 ? 'One thing is' : `${inWords(list.length)} things are`} waiting for a decision. Nothing changes until you choose.">
    {#snippet actions()}<Badge tone="warn">{list.length}</Badge>{/snippet}
    <ul class="c-list">
      {#each list as n (n.id)}
        {@const Icon = n.icon}
        <li>
          <IconTile tone={n.tone}><Icon /></IconTile>
          <div class="c-item"><span>{n.title}</span><span>{n.detail}</span></div>
          <Button size="sm" onclick={() => openNeed(n)}>{n.action}</Button>
        </li>
      {/each}
    </ul>
  </Card>
{/if}

<style>
  .ok { color: var(--ok); display: inline-flex; }
  .brief { display: flex; align-items: center; gap: 12px; width: 100%; padding: 16px; text-align: left; border-radius: var(--radius-lg); background: color-mix(in oklab, var(--warn) 13%, var(--surface)); border: 1px solid color-mix(in oklab, var(--warn) 40%, transparent); }
</style>
