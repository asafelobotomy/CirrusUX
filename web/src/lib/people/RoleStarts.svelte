<script lang="ts">
  // What a role starts with, for everyone who has it.
  import { untrack } from 'svelte';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Areas from './Areas.svelte';
  import { AREAS, ROLES, type Perms, type Person, type Role, type RolePerms } from './people';
  let { open = $bindable(false), roles, starts, people, save }: {
    open?: boolean; roles: RolePerms; starts: RolePerms; people: Person[]; save: (r: RolePerms) => Promise<boolean>;
  } = $props();
  let role = $state<Role>('member');
  let draft = $state<RolePerms>(untrack(() => structuredClone($state.snapshot(roles)) as RolePerms));
  $effect(() => { if (open) draft = structuredClone($state.snapshot(roles)) as RolePerms; });
  const changed = $derived(ROLES.some((r) => r.id !== 'owner' && AREAS.some((a) => draft[r.id][a.id] !== roles[r.id][a.id])));
  const usual = $derived(AREAS.every((a) => draft[role][a.id] === starts[role][a.id]));
  const count = $derived(people.filter((p) => p.role === role).length);
</script>

<Dialog bind:open label="What a role starts with" wide>
  <div class="c-stack">
    <div><h2>What a role starts with</h2><p class="muted">A change reaches everyone with that role, except in the boxes you changed for them.</p></div>
    <Segmented label="Role" bind:value={role} options={ROLES.filter((r) => r.id !== 'owner').map((r) => ({ value: r.id, label: r.label }))} />
    <Areas {role} perms={{}} roles={draft} change={(p) => (draft[role] = { ...draft[role], ...p } as Perms)} />
    <div class="c-between">
      <p class="c-small muted">{count === 1 ? '1 person has' : `${count} people have`} this role.{#if !usual}{' '}<button class="c-link" onclick={() => (draft[role] = { ...starts[role] })}>Put back what it came with</button>{/if}</p>
      <div class="c-end"><Button onclick={() => (open = false)}>Cancel</Button><Button variant="primary" disabled={!changed} onclick={async () => { if (await save($state.snapshot(draft) as RolePerms)) open = false; }}>Save</Button></div>
    </div>
  </div>
</Dialog>
