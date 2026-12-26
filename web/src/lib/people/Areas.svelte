<script lang="ts">
  // What someone may do, area by area, as rows: for a new person, and for
  // what a role starts with.
  import Segmented from '../components/Segmented.svelte';
  import Folders from './Folders.svelte';
  import { AREAS, levelFor, roleLabel, withLevel, type Perms, type PersonFolder, type Role, type RolePerms } from './people';
  import { Lock } from '../icons';
  let { role, perms, roles, change, folders, setFolders, drives = [] }: {
    role: Role; perms: Partial<Perms>; roles: RolePerms; change: (p: Partial<Perms>) => void;
    folders?: PersonFolder[]; setFolders?: (f: PersonFolder[]) => void; drives?: string[];
  } = $props();
  const p = $derived({ role, perms });
</script>

<div>
  {#each AREAS as a (a.id)}
    {@const level = levelFor(p, a.id, roles)}
    <div class="row">
      <div class="t"><strong>{a.title}{#if role !== 'owner' && level !== roles[role][a.id]}<em>changed from {roleLabel(role)}</em>{/if}</strong>{#if a.hint}<p>{a.hint}</p>{/if}</div>
      {#if role === 'owner'}<span class="fixed"><Lock size={13} />Everything</span>
      {:else}<Segmented label={a.title} bind:value={() => level, (v) => change(withLevel(p, a.id, v, roles))} options={a.levels.map((l) => ({ value: l.value, label: l.label }))} />{/if}
      {#if a.id === 'files' && level === 'own' && role !== 'owner' && folders && setFolders}<div class="f"><Folders {folders} change={setFolders} suggest={drives} /></div>{/if}
    </div>
  {/each}
  <div class="row"><div class="t"><strong>People and sign-in rules</strong><p>Owners only. This can't be given to other roles.</p></div><span class="fixed"><Lock size={13} />{role === 'owner' ? 'Everything' : 'None'}</span></div>
</div>

<style>
  .row { display: flex; align-items: center; justify-content: space-between; gap: 8px 16px; flex-wrap: wrap; padding: 14px 0; border-bottom: 1px solid var(--border); }
  .row:last-child { border-bottom: 0; padding-bottom: 0; }
  .t { flex: 1 1 220px; min-width: 0; }
  strong { font-size: 0.934rem; font-weight: 600; }
  em { margin-left: 8px; font-style: normal; font-weight: 500; font-size: 0.834rem; color: var(--warn); }
  p { margin-top: 2px; font-size: 0.867rem; color: var(--text-muted); }
  .fixed { display: inline-flex; align-items: center; gap: 6px; font-size: 0.867rem; color: var(--text-faint); }
  .f { flex: 1 0 100%; }
</style>
