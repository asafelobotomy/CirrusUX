<script lang="ts">
  // One-time links for accounts that have no way to sign in yet.
  import { onMount } from 'svelte';
  import Card from '../../lib/components/Card.svelte';
  import Button from '../../lib/components/Button.svelte';
  import CodeLine from '../../lib/components/CodeLine.svelte';
  import { api, mode } from '../../lib/api.svelte';
  import { toast } from '../../lib/state/ui.svelte';

  interface Person { id: string; name: string; password: boolean; tailscale: string; off: boolean }
  let waiting = $state<Person[]>([]);
  let links = $state<Record<string, string>>({});
  let passwords = $state(true);

  onMount(async () => {
    if (!mode.live) return;
    try {
      const r = await api<{ people: Person[]; local: boolean; rules: { password: boolean } }>('/api/people');
      waiting = r.people.filter((p) => !p.password && !p.tailscale && !p.off);
      passwords = r.local && r.rules.password;
    } catch {
      /* the People page lists them too */
    }
  });

  async function make(p: Person) {
    try {
      const r = await api<{ path: string; base: string }>(`/api/people/${encodeURIComponent(p.id)}/invite`, { method: 'POST' });
      links[p.id] = r.base + r.path;
    } catch (e) {
      toast((e as Error).message, 'warn');
    }
  }
</script>

{#if waiting.length}
  <Card title="Send them their link" subtitle={passwords ? 'It opens once, for 48 hours, and lets them choose their own password. Send it only to them.' : `They can't sign in yet: passwords are off, or the panel has no local address for them. The People page says how to change that.`}>
    {#if passwords}
      <ul class="c-list">
        {#each waiting as p (p.id)}
          <li>
            <div class="c-item"><span>{p.name || p.id}</span>{#if links[p.id]}<CodeLine text={links[p.id]} label="Copy the link" />{:else}<span class="mono">{p.id}</span>{/if}</div>
            {#if !links[p.id]}<Button size="sm" onclick={() => void make(p)}>Make a link</Button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
  </Card>
{/if}
