<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Toggle from '../lib/components/Toggle.svelte';
  import PeopleTable from '../lib/people/PeopleTable.svelte';
  import PersonForm from '../lib/people/PersonForm.svelte';
  import PersonDrawer from '../lib/people/PersonDrawer.svelte';
  import RulesCard from '../lib/people/RulesCard.svelte';
  import RoleStarts from '../lib/people/RoleStarts.svelte';
  import LinkDialog from '../lib/people/LinkDialog.svelte';
  
  import { useCrumbs } from '../lib/shell/crumbs.svelte';
  import { addPerson, dropRequest, invite, loadPeople, putPerson, putRoles, putRules, putShared, removePerson, resetPerson } from '../lib/people/api';
  import { draftEdit, draftProblem, newDraft, roleLabel, ROLES, standing, strangers, type Draft, type Login, type PeopleInfo, type Person, type PersonEdit, type RolePerms, type Rules } from '../lib/people/people';
  import { fmtAgo, now } from '../lib/time.svelte';
  import { ask, go, toast, ui } from '../lib/state/ui.svelte';
  import { isOwner, mode } from '../lib/api.svelte';
  import { live } from '../lib/state/live.svelte';
  import { countWords } from '../lib/git/people';
  import { Info, TriangleAlert, UserPlus } from '../lib/icons';

  let info = $state<PeopleInfo | null>(null);
  let error = $state('');
  let draft = $state<Draft>(newDraft());
  let busy = $state(false);
  let openId = $state('');
  let link = $state<{ name: string; url: string; expires: string } | null>(null);
  let rolesOpen = $state(false);

  const adding = $derived(ui.sub === 'new');
  const me = $derived(mode.live ? mode.user : 'alice');
  const opened = $derived(info?.people.find((p) => p.id === openId) ?? null);
  const drives = $derived(live.folders.map((f) => f.path).filter((p) => p.startsWith('/')));
  const missing = $derived(info ? draftProblem(draft, info.people.map((p) => p.id)) : '');
  useCrumbs(() => (adding ? [{ label: 'Add a person' }] : []));

  async function load(): Promise<void> {
    try {
      info = await loadPeople();
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => { if (isOwner()) void load(); });

  /** Runs a change, then shows what the gateway now has. */
  async function run(what: () => Promise<unknown>, said?: string): Promise<boolean> {
    let ok = true;
    try {
      await what();
      if (said) toast(said, 'ok');
    } catch (e) {
      ok = false;
      toast((e as Error).message, 'warn');
    }
    await load();
    return ok;
  }

  const name = (p: Person) => p.name || p.id;
  const save = (p: Person, e: PersonEdit, said: string) => run(() => putPerson(p.id, e), said);

  // A box changes at once, but handing over the server is asked about first.
  function change(p: Person, e: PersonEdit): void {
    const more: string[] = [];
    if (e.role && e.role !== p.role && (e.role === 'owner' || e.role === 'admin')) more.push(e.role === 'owner' ? `${name(p)} can do everything you can, and take your own account away.` : `${name(p)} can install apps, change accounts and update the server.`);
    if (e.perms?.server === 'all' && p.perms.server !== 'all') more.push(`${name(p)} can update the server, change its accounts and its network.`);
    if (e.perms?.terminal === 'allowed' && p.perms.terminal !== 'allowed') more.push(`${name(p)} can open a terminal, with a key or password of a server account.`);
    if (!more.length) return void save(p, e, `${name(p)}'s account changed`);
    ask({
      title: `Give ${name(p)} more of ${mode.server}?`, body: more.join(' '), command: `Role: ${roleLabel(e.role ?? p.role)}`, undoNote: 'Change it back here at any time. It stops working at once.',
      undo: `Role: ${roleLabel(p.role)}`, confirmLabel: 'Allow it', changelog: `Changed what ${name(p)} may do`, run: () => void save(p, e, `${name(p)}'s account changed`),
    });
  }

  async function makeLink(p: Person): Promise<void> {
    await run(async () => (link = { name: name(p), ...(await invite(p.id)) }));
  }
  function askLink(p: Person): void {
    if (!p.password) return void makeLink(p);
    ask({ title: `Make a link for ${name(p)}?`, body: 'Whoever opens it first can choose a new password for this account. Their old password works until then.', command: `Link for ${p.id}, 48 hours`, confirmLabel: 'Make the link', undoNote: 'A new link replaces this one.', undo: 'Make another link', changelog: `Made a link for ${name(p)}`, run: () => void makeLink(p) });
  }
  function reset(p: Person, twoStep: boolean): void {
    if (!twoStep) return void run(() => resetPerson(p.id, false), `${name(p)} can try again`);
    ask({ title: `Turn off codes for ${name(p)}?`, body: `Until ${name(p)} sets them up again, their password alone is enough${info?.rules.twoStep === 'optional' ? '' : ', but your rules make them do that at the next sign-in'}. Be sure it is really ${name(p)} who asked.`, command: `Two-step codes of ${p.id}`, confirmLabel: 'Turn off codes', danger: true, undoNote: `${name(p)} sets them up again.`, undo: 'Set up codes', changelog: `Turned off codes for ${name(p)}`, run: () => void run(() => resetPerson(p.id, true), 'Codes are off') });
  }
  function remove(p: Person): void {
    openId = '';
    ask({
      title: `Remove ${name(p)}?`, body: `${name(p)} is signed out everywhere at once. To keep the account for later, switch it off instead.`,
      will: ['Their settings, boards and Git access tokens are deleted', 'Repositories and files they made stay', 'What they did stays in Activity'],
      command: `Account ${p.id}`, confirmLabel: 'Remove', danger: true, typed: p.id, changelog: `Removed the account ${p.id}`, run: () => void run(() => removePerson(p.id), `${name(p)} was removed`),
    });
  }

  function startAdding(from?: Login): void {
    draft = newDraft(from);
    go('people', 'new');
  }
  async function add(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (missing || busy) return;
    busy = true;
    const d = $state.snapshot(draft) as Draft;
    if (await run(() => addPerson(draftEdit(d)), `${d.name || d.id} has an account`)) {
      go('people');
      const p = info?.people.find((x) => x.id === d.id);
      if (p && d.usePassword && d.how === 'link') await makeLink(p);
      draft = newDraft();
    }
    busy = false;
  }

  function setRules(r: Rules): void {
    const weaker = !info ? '' : info.rules.twoStep !== 'optional' && r.twoStep === 'optional' ? 'A password alone will be enough to sign in, for anyone who has not set up codes.'
      : info.rules.tailscale && !r.tailscale ? 'Everyone who has no password loses their way in, until you turn this on again.'
      : info.rules.password && !r.password ? 'Everyone who signed in with a password of their own is signed out at once.' : '';
    if (!weaker) return void run(() => putRules(r), 'Sign-in rules saved');
    ask({ title: 'Change the sign-in rules?', body: weaker, command: 'Sign-in rules', confirmLabel: 'Change them', undo: 'Change them back', undoNote: 'Change it back here at any time.', changelog: 'Changed the sign-in rules', run: () => void run(() => putRules(r), 'Sign-in rules saved') });
  }
  function setShared(on: boolean): void {
    if (on) return void run(() => putShared(true), 'The shared password works again');
    ask({ title: 'Turn off the shared password?', body: 'Anyone signed in with it is signed out, and it stops opening the panel.', will: ['People use their own accounts from now on', `If nobody can get in, sudo cirrusux-setup panel-passwd on ${mode.gateway} makes a new one that works`], command: 'Shared password for the home network', confirmLabel: 'Turn it off', undo: 'Turn it on again here', undoNote: 'Turn it on again here.', changelog: 'Turned off the shared password', run: () => void run(() => putShared(false), 'The shared password is off') });
  }

  const title = $derived.by(() => {
    if (!info) return 'People';
    const n = info.people.filter((p) => !p.off).length;
    if (info.requests.length) return info.requests.length === 1 ? `${info.requests[0].name || info.requests[0].login} is asking to be let in` : `${countWords(info.requests.length, 'person is', 'people are')} asking to be let in`;
    if (n === 0) return 'Nobody has an account yet';
    if (n === 1 && info.people.some((p) => p.id === me && !p.off)) return 'Only you use this panel';
    return `${countWords(n, 'person uses', 'people use')} this panel`;
  });
  const stuck = $derived(info?.people.filter((p) => standing(p, now())?.tone === 'warn') ?? []);
</script>

{#if !isOwner()}
  <PageHead title="Only owners manage people" lede="Ask an owner if you need to do more, or if someone else should have an account." />
{:else if error && !info}
  <PageHead title="The accounts didn't load" lede={error} />
{:else if info && adding}
  <form class="c-page" onsubmit={add}>
    <PageHead title="Add a person" lede="{draft.name.trim() || 'They'} {draft.name.trim() ? 'gets' : 'get'} a CirrusUX account of their own on {mode.server}." />
    <PersonForm bind:draft roles={info.roles} rules={info.rules} taken={info.people.map((p) => p.id)} logins={[...info.requests, ...strangers(info)]} {drives} local={info.local} header={info.auth === 'header'} />
    <p class="c-note"><Info size={15} /><span>This account is for the panel. Logging in to {mode.server} itself, for SSH and file transfer, is separate: see <a href="#/accounts">Accounts</a>.</span></p>
    <div class="c-between foot"><Button onclick={() => go('people')}>Cancel</Button><div class="c-end">{#if missing && (draft.name || draft.id)}<span class="c-small muted">{missing}</span>{/if}<Button variant="primary" type="submit" disabled={!!missing || busy}>Add {draft.name.trim() || 'them'}</Button></div></div>
  </form>
{:else}
  <div class="c-page">
    <PageHead {title} lede="Each person has an account of their own, and does what you allow them to.">
      {#snippet actions()}<Button variant="primary" onclick={() => startAdding()} disabled={!info || !!info.broken}>{#snippet icon()}<UserPlus />{/snippet}Add a person</Button>{/snippet}
    </PageHead>
    {#if info}
      {#if info.broken}<Card tone="bad" title="The accounts can't be changed"><p class="muted">{info.broken}. Until it is repaired, only the logins in CIRRUS_ALLOWED_USERS and the shared password get in. The file is people.json in the gateway's data folder.</p></Card>{/if}
      {#each info.requests as r (r.login)}
        <Card tone="warn"><div class="c-between">
          <div class="c-item"><strong>{r.name || r.login} opened the panel {fmtAgo(new Date(r.at))}</strong><span>Signed in as {r.login}. They see a page saying you have been asked.</span></div>
          <div class="c-end"><Button onclick={() => startAdding(r)}>Let them in…</Button><Button variant="ghost" onclick={() => run(() => dropRequest(r.login), 'Request dropped')}>Not now</Button></div>
        </div></Card>
      {/each}
      <Card title="People and what they may do" subtitle="Choose a role to fill someone's row, then change any box that doesn't fit. A change counts at once.">
        <PeopleTable people={info.people} roles={info.roles} {me} others={strangers(info)} {change} open={(p) => (openId = p.id)} make={startAdding} {drives} />
        {#if stuck.length}<p class="c-note"><TriangleAlert size={15} />{stuck.map(name).join(', ')} can't sign in yet. Open the name to add a login or make a link.</p>{/if}
        <h3 class="c-eyebrow">The four roles</h3>
        <ul class="roles">{#each ROLES as r}<li><strong>{r.label}</strong><small>{r.hint}</small></li>{/each}</ul>
        <div><button class="c-link" onclick={() => (rolesOpen = true)}>Change what a role starts with, for everyone who has it</button></div>
      </Card>

      <RulesCard rules={info.rules} people={info.people} change={setRules} local={info.local} shared={info.shared === 'on'} header={info.auth === 'header'} />

      {#if info.shared !== 'none'}
        <Card tone={info.shared === 'on' && info.people.length > 1 ? 'warn' : undefined}>
          <Toggle label="The shared password for the home network" hint={info.shared === 'on' ? 'One password that opens everything, with no code and no name in Activity. Turn it off once everyone has an account.' : "It's off. Everyone uses an account of their own."} bind:checked={() => info!.shared === 'on', setShared} />
        </Card>
      {/if}
      <p class="c-note"><Info size={15} /><span>Logging in to {mode.server} itself, for SSH and file transfer, is separate from the panel: see <a href="#/accounts">Accounts</a>. Your own password and codes are under <a href="#/my-sign-in">Your own sign-in</a>.</span></p>
      <PersonDrawer person={opened} {info} {me} close={() => (openId = '')} {save} link={askLink} {reset} {remove} />
      <RoleStarts bind:open={rolesOpen} roles={info.roles} starts={info.starts} people={info.people} save={(r: RolePerms) => run(() => putRoles(r), 'Roles saved')} />
      <LinkDialog bind:link />
    {:else}<p class="muted">Looking…</p>{/if}
  </div>
{/if}

<style>
  .foot { padding-top: 20px; border-top: 1px solid var(--border); }
  h3 { margin-bottom: -6px; }
  .roles { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 8px; }
  .roles li { display: flex; flex-direction: column; gap: 2px; padding: 11px 13px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
  .roles strong { font-size: 0.9rem; }
  .roles small { font-size: 0.834rem; color: var(--text-muted); }
</style>
