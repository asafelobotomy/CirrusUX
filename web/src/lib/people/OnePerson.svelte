<script lang="ts">
  // The People page while the panel is for one person, its owner: how they
  // sign in, and any other login the server's settings still let in.
  import PageHead from '../components/PageHead.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Toggle from '../components/Toggle.svelte';
  import OwnSignIn from './OwnSignIn.svelte';
  import PersonDrawer from './PersonDrawer.svelte';
  import RulesCard from './RulesCard.svelte';
  import { loadPeople, putPerson, putRules, putShared, removePerson, resetPerson } from './api';
  import { extraLogins, names, type PeopleInfo, type Person, type Rules } from './people';
  import { ask, toast } from '../state/ui.svelte';
  import { mode, signOut } from '../api.svelte';
  import { countWords } from '../git/people';
  import { Info, LogOut } from '../icons';

  let info = $state<PeopleInfo | null>(null);
  let error = $state('');
  let openId = $state('');
  const me = $derived(mode.live ? mode.user : 'alice');
  const mine = $derived(info?.people.some((p) => p.id === me) ?? false);
  const others = $derived(info ? extraLogins(info.people, me) : []);
  // Signed in with the shared password, the owner's account isn't "me".
  const extra = $derived(mine ? others.length : Math.max(0, others.length - 1));
  const opened = $derived(info?.people.find((p) => p.id === openId) ?? null);
  const name = (p: Person) => p.name || p.id;

  async function load(): Promise<void> {
    try {
      info = await loadPeople();
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => { void load(); });

  async function run(what: () => Promise<unknown>, said: string): Promise<boolean> {
    let ok = true;
    try {
      await what();
      toast(said, 'ok');
    } catch (e) {
      ok = false;
      toast((e as Error).message, 'warn');
    }
    await load();
    return ok;
  }

  function remove(p: Person): void {
    openId = '';
    ask({
      title: `Remove ${name(p)}?`, body: `${p.tailscale || p.id} is signed out at once and can't open the panel any more. Be sure it isn't a login of your own that you still need.`,
      will: ['Its settings, boards and Git access tokens are deleted', 'Repositories and files stay', 'What it did stays in Activity'],
      command: `Account ${p.id}`, confirmLabel: 'Remove', danger: true, typed: p.id, changelog: `Removed the account ${p.id}`, run: () => void run(() => removePerson(p.id), `${name(p)} was removed`),
    });
  }
  function reset(p: Person, twoStep: boolean): void {
    if (!twoStep) return void run(() => resetPerson(p.id, false), 'Unlocked');
    ask({ title: `Turn off codes for ${name(p)}?`, body: 'Until they are set up again, the password alone is enough.', command: `Two-step codes of ${p.id}`, confirmLabel: 'Turn off codes', danger: true, undo: 'Set up codes', undoNote: 'Set them up again at the next sign-in.', changelog: `Turned off codes for ${name(p)}`, run: () => void run(() => resetPerson(p.id, true), 'Codes are off') });
  }
  function setRules(r: Rules): void {
    const weaker = !info ? '' : info.rules.twoStep !== 'optional' && r.twoStep === 'optional' ? 'Your password alone will be enough to sign in, unless you have set up codes.'
      : info.rules.tailscale && !r.tailscale ? 'You can only sign in with a password then, on the home address.'
      : info.rules.password && !r.password ? 'Your own password stops working until you turn this on again.' : '';
    if (!weaker) return void run(() => putRules(r), 'Sign-in rules saved');
    ask({ title: 'Change the sign-in rules?', body: weaker, command: 'Sign-in rules', confirmLabel: 'Change them', undo: 'Change them back', undoNote: 'Change it back here at any time.', changelog: 'Changed the sign-in rules', run: () => void run(() => putRules(r), 'Sign-in rules saved') });
  }
  function setShared(on: boolean): void {
    if (on) return void run(() => putShared(true), 'The shared password works again');
    ask({ title: 'Turn off the shared password?', body: 'Any device signed in with it is signed out, and it stops opening the panel. Check first that you can sign in another way.', will: [`If you can't get in, sudo cirrusux-setup panel-passwd on ${mode.gateway} makes a new one that works`], command: 'Shared password for the home network', confirmLabel: 'Turn it off', undo: 'Turn it on again here', undoNote: 'Turn it on again here.', changelog: 'Turned off the shared password', run: () => void run(() => putShared(false), 'The shared password is off') });
  }
</script>

<div class="c-page">
  <PageHead title={extra ? `${countWords(extra, 'other login', 'other logins')} can open this panel` : 'Only you use this panel'}
    lede={extra ? 'CirrusUX is for one person for now. Remove the logins that are not yours.' : 'CirrusUX is for one person for now: you, its owner. Nobody else can be added or let in.'}>
    {#snippet actions()}{#if mode.local}<Button onclick={signOut}>{#snippet icon()}<LogOut />{/snippet}Sign out</Button>{/if}{/snippet}
  </PageHead>
  {#if error && !info}<Card tone="bad" title="The accounts didn't load"><p class="muted">{error}</p></Card>{/if}
  {#if info?.broken}<Card tone="bad" title="The accounts can't be changed"><p class="muted">{info.broken}. Until it is repaired, only the logins in CIRRUS_ALLOWED_USERS and the shared password get in. The file is people.json in the gateway's data folder.</p></Card>{/if}

  {#if info && others.length}
    <Card tone={extra ? 'warn' : undefined} title={mine ? 'Other logins that open this panel' : extra ? 'Logins that open this panel' : 'Your account'}
      subtitle={extra ? 'They come from CIRRUS_ALLOWED_USERS on the gateway, and each can do everything you can.' : 'You are using the shared password now. Sign in with this account to change its password or codes yourself.'}>
      <ul class="c-list">{#each others as p (p.id)}
        <li class="c-between"><div class="c-item"><strong>{name(p)}</strong><span>{[p.tailscale && `Signs in as ${p.tailscale}`, p.password && 'has a password', p.locked && 'locked'].filter(Boolean).join(' · ') || "Can't sign in"}</span></div>
          <div class="c-end"><Button size="sm" onclick={() => (openId = p.id)}>Open</Button>{#if extra}<Button size="sm" variant="danger" onclick={() => remove(p)}>Remove…</Button>{/if}</div></li>
      {/each}</ul>
    </Card>
  {/if}

  <OwnSignIn onready={() => void load()} />

  {#if info}
    <RulesCard rules={info.rules} people={info.people} change={setRules} local={info.local} shared={info.shared === 'on'} header={info.auth === 'header'} one />
    {#if info.shared !== 'none'}
      <Card tone={info.shared === 'on' && info.people.length ? 'warn' : undefined}>
        <Toggle label="The shared password for the home network" hint={info.shared === 'on' ? (info.people.length ? `It opens everything without a code. Turn it off once you can sign in as ${names(info.people)}.` : 'The only way in for now, and it asks for no code. Make your own account above, then turn this off.') : "It's off."} bind:checked={() => info!.shared === 'on', setShared} />
      </Card>
    {/if}
    <PersonDrawer person={opened} {info} {me} one close={() => (openId = '')} save={(p, e, said) => run(() => putPerson(p.id, e), said)} link={() => {}} {reset} {remove} />
  {/if}
  <p class="c-note"><Info size={15} /><span>Logging in to {mode.server} itself, for SSH and file transfer, is separate from the panel: see <a href="#/accounts">Accounts</a>.</span></p>
</div>
