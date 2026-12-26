<script lang="ts">
  // Everyone with an account, one row each, and what each may do, one box
  // for each area. It changes nothing itself: `change` gets what to set, so
  // the same table works on a draft (the setup wizard) and on the real thing.
  import { AREAS, areaOf, changedAreas, levelFor, levelOf, roleLabel, ROLES, standing, withLevel, type Area, type Login, type Person, type PersonEdit, type Role, type RolePerms } from './people';
  import { now } from '../time.svelte';
  import Choices from './Choices.svelte';
  import Folders from './Folders.svelte';
  import LevelMark from './LevelMark.svelte';
  import SignInMarks from './SignInMarks.svelte';
  import { ChevronDown, Lock, X } from '../icons';

  let { people, roles, me, others = [], change, open, make, drives = [] }: {
    people: Person[]; roles: RolePerms;
    /** The signed-in person's sign-in name. */
    me: string;
    /** People of the tailnet without an account. */
    others?: Login[];
    change: (p: Person, e: PersonEdit) => void;
    /** Opens everything about someone; without it, names aren't links. */
    open?: (p: Person) => void;
    make?: (l: Login) => void;
    drives?: string[];
  } = $props();

  /** The box that is open: whose, and which. */
  let box = $state<{ id: string; area: Area | 'role' } | null>(null);
  const toggle = (id: string, area: Area | 'role') => (box = box?.id === id && box.area === area ? null : { id, area });
  const letter = (p: { name?: string; id?: string; login?: string }) => (p.name || p.id || p.login || '?')[0].toUpperCase();

  function setRole(p: Person, role: string): void {
    change(p, { role: role as Role, perms: {} });
    box = null;
  }
  function setLevel(p: Person, area: Area, level: string): void {
    change(p, { perms: withLevel(p, area, level, roles) });
    if (level !== 'own' || area !== 'files') box = null; // folders to choose
  }
</script>

<div class="c-scroll">
  <table class="c-table" style:--min-table="820px">
    <thead><tr><th scope="col">Person</th><th scope="col">Role</th>{#each AREAS as a}<th scope="col">{a.label}</th>{/each}<th scope="col">People</th></tr></thead>
    <tbody>
      {#each people as p (p.id)}
        {@const st = standing(p, now())}
        {@const diff = changedAreas(p, roles)}
        {@const owner = p.role === 'owner'}
        <tr class:off={p.off} class:opened={box?.id === p.id}>
          <th scope="row">
            <span class="who">
              <span class="face" aria-hidden="true">{letter(p)}</span>
              <span class="n">
                <span>{#if open}<button class="name" onclick={() => open(p)}>{p.name || p.id}</button>{:else}<b>{p.name || p.id}</b>{/if}{#if p.name && p.name !== p.id}<code>{p.id}</code>{/if}</span>
                <span class="marks">
                  <SignInMarks tailscale={!!p.tailscale} password={p.password} codes={p.twoStep} />
                  {#if p.id === me}<small>You</small>{/if}
                  {#if st}<small class="c-{st.tone}">{st.text}</small>{/if}
                </span>
              </span>
            </span>
          </th>
          <td>
            <button class="role {p.role}" aria-expanded={box?.id === p.id && box.area === 'role'} aria-label="Role of {p.name || p.id}: {roleLabel(p.role)}" onclick={() => toggle(p.id, 'role')}>{roleLabel(p.role)}<ChevronDown size={13} /></button>
            {#if diff.length}<small class="diff">{diff.length} changed · <button onclick={() => change(p, { perms: {} })}>reset</button></small>{/if}
          </td>
          {#each AREAS as a (a.id)}
            {@const l = levelOf(a.id, levelFor(p, a.id, roles))}
            <td>
              {#if owner}<span class="fixed"><Lock size={12} />{l.short}</span>
              {:else}
                <button class="cell" class:diff={diff.includes(a.id)} aria-expanded={box?.id === p.id && box.area === a.id} aria-label="{a.label} for {p.name || p.id}: {l.label}{diff.includes(a.id) ? ', changed from the role' : ''}" onclick={() => toggle(p.id, a.id)}>
                  <LevelMark tone={l.tone} size={13} />{l.short}<ChevronDown size={12} />
                </button>
              {/if}
            </td>
          {/each}
          <td><span class="fixed"><Lock size={12} />{owner ? 'All' : 'None'}</span></td>
        </tr>
        {#if box?.id === p.id}
          {@const area = box.area}
          <tr class="panel"><td colspan={AREAS.length + 3}>
            <div class="c-stack in">
              <div class="c-between">
                <strong>{area === 'role' ? 'Role' : areaOf(area).title}, for {p.name || p.id}</strong>
                <button class="x" aria-label="Close" onclick={() => (box = null)}><X size={16} /></button>
              </div>
              {#if area === 'role'}
                <Choices label="Role" value={p.role} pick={(v) => setRole(p, v)} options={ROLES.map((r) => ({ value: r.id, label: r.label, hint: r.hint }))} />
                {#if diff.length}<p class="c-note">Choosing a role fills the row again, and the {diff.length === 1 ? 'box' : 'boxes'} you changed with it.</p>{/if}
              {:else}
                <Choices label={areaOf(area).title} value={levelFor(p, area, roles)} pick={(v) => setLevel(p, area, v)}
                  options={areaOf(area).levels.map((l) => ({ ...l, hint: l.hint + (l.value === roles[p.role][area] ? `. ${roleLabel(p.role)} starts with this` : '') }))} />
                {#if areaOf(area).hint}<p class="c-note">{areaOf(area).hint}</p>{/if}
                {#if area === 'files' && levelFor(p, 'files', roles) === 'own'}<Folders folders={p.folders} suggest={drives} change={(folders) => change(p, { folders })} />{/if}
              {/if}
            </div>
          </td></tr>
        {/if}
      {/each}
      {#each others as o (o.login)}
        <tr class="other">
          <th scope="row"><span class="who"><span class="face" aria-hidden="true">{letter(o)}</span><span class="n"><span><b>{o.name || o.login}</b></span><span class="marks"><SignInMarks tailscale /><small>Not added</small></span></span></span></th>
          <td colspan={AREAS.length + 2}>{#if make}<button class="c-link" onclick={() => make(o)}>Make an account</button>{/if}</td>
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<div class="legend c-small">
  <span><LevelMark tone="all" />All</span><span><LevelMark tone="part" />Partly: use, open or their own</span><span><LevelMark tone="look" />Look only</span><span><LevelMark tone="none" />None</span>
  <span><i class="swatch"></i>Changed from the role</span>
  <span><Lock size={13} />Fixed. An owner always has everything, and only owners manage people.</span>
</div>

<style>
  .who { display: flex; align-items: center; gap: 11px; }
  .face { flex: none; display: grid; place-items: center; width: 34px; height: 34px; border-radius: 50%; background: var(--surface-3); font-size: 0.867rem; font-weight: 700; color: var(--text); }
  .n { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .n > span:first-child { display: flex; align-items: baseline; gap: 6px; flex-wrap: wrap; }
  .n code { font-size: 0.8rem; font-weight: 400; color: var(--text-faint); overflow-wrap: anywhere; }
  .name { padding: 0; border: 0; background: none; color: var(--text); font: inherit; font-weight: 600; text-align: left; }
  .name:hover { text-decoration: underline; }
  .marks { display: flex; align-items: center; gap: 4px; flex-wrap: wrap; }
  .marks small { margin-left: 3px; font-size: 0.8rem; font-weight: 400; color: var(--text-muted); }
  .marks .c-warn { color: var(--warn); }
  .marks .c-bad { color: var(--bad); }
  .off .face, .off .name { opacity: 0.6; }
  .cell, .role, .fixed { display: inline-flex; align-items: center; gap: 6px; min-height: 30px; padding: 0 9px; border-radius: 9px; font-size: 0.834rem; font-weight: 600; white-space: nowrap; }
  .cell, .role { border: 1px solid var(--border); background: var(--surface-2); color: var(--text); }
  .cell :global(> svg), .role :global(> svg) { color: var(--text-faint); }
  .cell:hover, .role:hover { border-color: var(--border-strong); }
  .cell[aria-expanded='true'], .role[aria-expanded='true'] { border-color: var(--accent); }
  .cell.diff { border: 1px dashed var(--warn); }
  .role { border-radius: 999px; padding: 0 12px; }
  .member { background: var(--ok-soft); }
  .admin { background: var(--warn-soft); }
  .owner { background: var(--accent-soft); }
  .fixed { color: var(--text-faint); font-weight: 500; }
  small.diff { display: block; margin-top: 4px; font-size: 0.767rem; color: var(--warn); white-space: nowrap; }
  small.diff button { padding: 0; border: 0; background: none; color: inherit; font: inherit; text-decoration: underline; }
  tr.opened > * { border-bottom: 0; }
  .panel > td { padding: 0 0 14px; }
  .in { padding: 14px 16px; border: 1px solid color-mix(in oklab, var(--accent) 35%, var(--border)); border-radius: 14px; background: var(--accent-soft); color: var(--text); position: sticky; left: 0; max-width: min(100%, calc(100vw - 72px)); }
  .x { display: inline-flex; padding: 6px; border: 0; background: none; color: var(--text-muted); border-radius: 8px; }
  .x:hover { color: var(--text); background: var(--hover); }
  .other b { color: var(--text-muted); }
  .legend { display: flex; flex-wrap: wrap; gap: 8px 18px; color: var(--text-muted); }
  .legend span { display: inline-flex; align-items: center; gap: 7px; }
  .legend :global(svg) { flex: none; }
  .swatch { width: 18px; height: 12px; border-radius: 4px; border: 1px dashed var(--warn); }
</style>
