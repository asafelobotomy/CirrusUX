<script lang="ts">
  // The People step: the People page's own table, form and rules, working on
  // a list that is kept until the last step.
  import Head from './Head.svelte';
  import Note from './Note.svelte';
  import TailscaleSignin from './TailscaleSignin.svelte';
  import Button from '../../lib/components/Button.svelte';
  import Card from '../../lib/components/Card.svelte';
  import OwnSignIn from '../../lib/people/OwnSignIn.svelte';
  import PeopleTable from '../../lib/people/PeopleTable.svelte';
  import PersonForm from '../../lib/people/PersonForm.svelte';
  import RoleStarts from '../../lib/people/RoleStarts.svelte';
  import RulesCard from '../../lib/people/RulesCard.svelte';
  import { loadPeople } from '../../lib/people/api';
  import { draftProblem, newDraft, ROLES, strangers, type Draft, type Login, type PeopleInfo, type Person, type PersonEdit } from '../../lib/people/people';
  import { asPlanned, withEdit } from '../../lib/setup/people';
  import { goStep, inner, wizard } from '../../lib/setup/wizard.svelte';
  import { mode } from '../../lib/api.svelte';
  import { live } from '../../lib/state/live.svelte';
  import { now } from '../../lib/time.svelte';
  import { ChevronRight, KeyRound, UserPlus } from '../../lib/icons';

  let info = $state<PeopleInfo | null>(null);
  let error = $state('');
  let without = $state(false);
  let draft = $state<Draft>(newDraft());
  let rolesOpen = $state(false);

  const page = $derived(inner());
  const ts = $derived(wizard.view!.tailscale);
  // A reverse proxy that signs people in has no use for Tailscale.
  const signin = $derived(!without && !ts.on && ts.state !== 'done' && info?.auth !== 'header');
  const me = $derived(mode.live ? mode.user : 'alice');
  const d = $derived(wizard.people);
  const rules = $derived(d.rules ?? info?.rules);
  const roles = $derived(d.starts ?? info?.roles);
  const people = $derived(info ? asPlanned(info.people, d, new Date(now().getTime() + 48 * 3600_000).toISOString()) : []);
  const taken = $derived(people.map((p) => p.id));
  const others = $derived(info ? strangers({ ...info, people, requests: [] }).concat(info.requests).filter((l, i, all) => !people.some((p) => p.tailscale === l.login) && all.findIndex((x) => x.login === l.login) === i) : []);
  const drives = $derived(live.folders.map((f) => f.path).filter((p) => p.startsWith('/')));
  const missing = $derived(draftProblem(draft, taken));

  $effect(() => {
    void ts.state; // signing in to Tailscale brings the tailnet's people
    loadPeople().then((i) => ((info = i), (error = '')), (e) => (error = (e as Error).message));
  });

  function change(p: Person, e: PersonEdit) {
    const added = wizard.people.add.find((x) => x.id === p.id);
    if (added) return void Object.assign(added, e);
    wizard.people = withEdit($state.snapshot(wizard.people) as typeof wizard.people, info!.people.find((x) => x.id === p.id)!, e);
  }
  function make(from?: Login) {
    draft = newDraft(from);
    goStep('people', 'new');
  }
  function add(e: SubmitEvent) {
    e.preventDefault();
    if (missing) return;
    wizard.people.add.push($state.snapshot(draft) as Draft);
    goStep('people');
  }
</script>

{#if page === 'new' && info && roles && rules}
  <form class="c-page" onsubmit={add}>
    <Head title="Add a person" lede="{draft.name.trim() ? `${draft.name.trim()} gets` : 'They get'} a CirrusUX account of their own on {mode.server}, when you finish setup." />
    <PersonForm bind:draft {roles} {rules} {taken} logins={others} {drives} local={info.local} header={info.auth === 'header'} later="when setup is finished" />
    <div class="c-between foot">
      <Button size="lg" onclick={() => goStep('people')}>Cancel</Button>
      <div class="c-end">{#if missing && (draft.name || draft.id)}<span class="c-small muted">{missing}</span>{/if}<Button size="lg" variant="primary" type="submit" disabled={!!missing}>Add {draft.name.trim() || 'them'}</Button></div>
    </div>
  </form>
{:else if page === 'you'}
  <Head title="Your own sign-in" lede="A way in that is only yours, for when Tailscale isn't there. Each part here is saved straight away, because a code has to be checked before it counts." />
  <OwnSignIn />
  <div class="foot"><Button size="lg" onclick={() => goStep('people')}>Back to People</Button></div>
{:else if signin}
  <Head title="Who else is this for?" lede="First, connect to Tailscale. That is how people sign in from anywhere." />
  <TailscaleSignin onskip={() => (without = true)} />
{:else}
  <Head title="Who else is this for?" lede="Give each person an account of their own. Skip this if it's only you." />
  {#if error && !info}<Note title="The accounts didn't load" tone="bad"><span>{error}</span></Note>{/if}
  {#if info?.broken}<Note title="The accounts can't be changed" tone="bad"><span>{info.broken}</span></Note>{/if}
  {#if info && roles && rules}
    <Card title="People and what they may do" subtitle="Choose a role to fill someone's row, then change any box that doesn't fit.">
      {#snippet actions()}<Button variant="primary" onclick={() => make()}>{#snippet icon()}<UserPlus />{/snippet}Add a person</Button>{/snippet}
      {#if mode.live && !info.people.length}<Note title="Nobody has an account yet"><span>{mode.local ? 'You are using the shared password. Make an account for yourself first, as an Owner, so that you have a way in of your own.' : 'Start with one for yourself, as an Owner.'}</span></Note>{/if}
      {#if people.length || others.length}<PeopleTable {people} {roles} {me} {others} {change} {make} {drives} />{/if}
      {#if d.add.length}
        <p class="c-small muted">New: {#each d.add as p, i (p.id)}{#if i}, {/if}{p.name || p.id} <button class="c-link" aria-label="Don't add {p.name || p.id}" onclick={() => (wizard.people.add = d.add.filter((x) => x.id !== p.id))}>remove</button>{/each}. Their accounts are made when you finish setup.</p>
      {/if}
      <h3 class="c-eyebrow">The four roles</h3>
      <ul class="roles">{#each ROLES as r (r.id)}<li><strong>{r.label}</strong><small>{r.hint}</small></li>{/each}</ul>
      <div><button class="c-link" onclick={() => (rolesOpen = true)}>Change what a role starts with, for everyone who has it</button></div>
    </Card>
    {#if info.people.some((p) => p.id === me)}<button class="you" onclick={() => goStep('people', 'you')}>
      <KeyRound size={18} /><span class="c-item"><span>Your own password and two-step codes</span><span>A way in for you when Tailscale isn't there</span></span><ChevronRight size={16} />
    </button>{/if}
    <RulesCard {rules} {people} change={(r) => (wizard.people.rules = JSON.stringify(r) === JSON.stringify(info!.rules) ? null : r)} local={info.local} shared={info.shared === 'on'} header={info.auth === 'header'} />
    <p class="c-small muted">Logging in to {mode.server} itself, for SSH and file transfer, is separate from the panel. That is on the Accounts page.</p>
    <RoleStarts bind:open={rolesOpen} {roles} starts={info.starts} {people} save={(r) => { wizard.people.starts = JSON.stringify(r) === JSON.stringify(info!.roles) ? null : r; return Promise.resolve(true); }} />
  {:else if !error}<p class="muted">Looking…</p>{/if}
{/if}

<style>
  .foot { padding-top: 20px; border-top: 1px solid var(--border); }
  h3 { margin-bottom: -6px; }
  .roles { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 8px; }
  .roles li { display: flex; flex-direction: column; gap: 2px; padding: 11px 13px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
  .roles strong { font-size: 0.9rem; }
  .roles small { font-size: 0.834rem; color: var(--text-muted); }
  .you { display: flex; gap: 14px; align-items: center; padding: 14px 18px; border-radius: var(--radius); background: var(--surface); border: 1px solid var(--border); text-align: left; }
  .you:hover { border-color: var(--border-strong); }
  .you > :global(svg) { flex: none; color: var(--accent); }
  .you > :global(svg:last-child) { color: var(--text-faint); }
</style>
