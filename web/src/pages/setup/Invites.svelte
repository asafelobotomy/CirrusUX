<script lang="ts">
  // One-time links for accounts that have no way to sign in yet.
  import { onMount } from 'svelte';
  import Card from '../../lib/components/Card.svelte';
  import Button from '../../lib/components/Button.svelte';
  import LinkDialog from '../../lib/people/LinkDialog.svelte';
  import { invite, loadPeople } from '../../lib/people/api';
  import type { PeopleInfo } from '../../lib/people/people';
  import { toast } from '../../lib/state/ui.svelte';

  let info = $state<PeopleInfo | null>(null);
  let link = $state<{ name: string; url: string; expires: string } | null>(null);
  let made = $state<string[]>([]);
  const waiting = $derived(info?.people.filter((p) => !p.password && !p.tailscale && !p.off) ?? []);
  const can = $derived(!!info?.local && info.rules.password);

  onMount(() => void loadPeople().then((i) => (info = i), () => undefined)); // the People page lists them too

  async function make(id: string, name: string) {
    try {
      link = { name, ...(await invite(id)) };
      made.push(id);
    } catch (e) {
      toast((e as Error).message, 'warn');
    }
  }
</script>

{#if waiting.length}
  <Card title="Send them their link" subtitle={can ? 'It works once, for 48 hours, and lets them choose their own password.' : "They can't sign in yet, because passwords are off or the panel has no address of its own. Give them a Tailscale login on the People page."}>
    {#if can}
      <ul class="c-list">
        {#each waiting as p (p.id)}
          <li><div class="c-item"><span>{p.name || p.id}</span><span class="mono">{p.id}</span></div><Button size="sm" onclick={() => void make(p.id, p.name || p.id)}>{made.includes(p.id) ? 'Make another link' : 'Make a link'}</Button></li>
        {/each}
      </ul>
    {/if}
  </Card>
{/if}
<LinkDialog bind:link />
