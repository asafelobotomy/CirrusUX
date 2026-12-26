<script lang="ts">
  // The People page while the panel is for one person, its owner: how they
  // sign in, and accounts left over from a version that let several in.
  import PageHead from '../components/PageHead.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Toggle from '../components/Toggle.svelte';
  import OwnSignIn from './OwnSignIn.svelte';
  import PersonDrawer from './PersonDrawer.svelte';
  import RulesCard from './RulesCard.svelte';
  import { loadPeople, putPerson, putRules, putShared, removePerson, resetPerson } from './api';
  import { leftOver, type PeopleInfo, type Person, type Rules } from './people';
  import { ask, toast } from '../state/ui.svelte';
  import { mode, signOut } from '../api.svelte';
  import { Info, LogOut, Trash2 } from '../icons';

  let info = $state<PeopleInfo | null>(null);
  let error = $state('');
  let openId = $state('');
  const me = $derived(mode.live ? mode.user : 'alice');
  const old = $derived(info ? leftOver(info) : []);
  // Signed in with the home network password, the owner's account isn't "me".
  const yours = $derived(info?.people.find((p) => p.id === info!.owner && p.id !== me) ?? null);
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
      title: `Remove ${name(p)}?`, body: p.id === info?.owner ? 'This is your own account. Without it, you can only get in with the home network password.' : `${p.tailscale || p.id} can't open the panel. This deletes the leftover account.`,
      will: ['Deletes its settings, boards and Git access tokens', 'Keeps repositories and files', 'Keeps its entries in Activity'],
      command: `Account ${p.id}`, confirmLabel: 'Remove', danger: true, typed: p.id, changelog: `Removed the account ${p.id}`, run: () => void run(() => removePerson(p.id), `${name(p)} was removed`),
    });
  }
  function reset(p: Person, twoStep: boolean): void {
    if (!twoStep) return void run(() => resetPerson(p.id, false), 'Unlocked');
    ask({ title: `Turn off codes for ${name(p)}?`, body: 'The password alone will be enough to sign in.', command: `Two-step codes of ${p.id}`, confirmLabel: 'Turn off codes', danger: true, undo: 'Set up codes', undoNote: 'You can set them up again.', changelog: `Turned off codes for ${name(p)}`, run: () => void run(() => resetPerson(p.id, true), 'Codes are off') });
  }
  function setRules(r: Rules): void {
    const weaker = !info ? '' : info.rules.twoStep !== 'optional' && r.twoStep === 'optional' ? 'Your password alone will be enough to sign in, unless you set up codes.'
      : info.rules.tailscale && !r.tailscale ? 'You can then only sign in with a password, at the home address.'
      : info.rules.password && !r.password ? 'Your own password stops working until you turn this on again.' : '';
    if (!weaker) return void run(() => putRules(r), 'Sign-in rules saved');
    ask({ title: 'Change the sign-in rules?', body: weaker, command: 'Sign-in rules', confirmLabel: 'Change', undo: 'Change back', undoNote: 'Change it back here at any time.', changelog: 'Changed the sign-in rules', run: () => void run(() => putRules(r), 'Sign-in rules saved') });
  }
  function setShared(on: boolean): void {
    if (on) return void run(() => putShared(true), 'The home network password works again');
    ask({ title: 'Turn off the home network password?', body: 'Devices signed in with it are signed out. Check first that you can sign in another way.', will: [`Locked out? Run sudo cirrusux-setup panel-passwd on ${mode.gateway} for a new one`, 'Git access tokens and connected apps made with it are deleted'], command: 'Home network password', confirmLabel: 'Turn off', undo: 'Turn it on again here', undoNote: 'Turn it on again here. Deleted tokens and apps must be made again.', changelog: 'Turned off the home network password', run: () => void run(() => putShared(false), 'The home network password is off') });
  }
</script>

{#snippet about(p: Person)}
  <div class="c-item"><strong>{name(p)}</strong><span>{[p.tailscale && `Signs in as ${p.tailscale}`, p.password && 'has a password', p.locked && 'locked'].filter(Boolean).join(' · ') || 'No way to sign in'}</span></div>
{/snippet}

<div class="c-page">
  <PageHead title="Only you use this panel" lede="Nobody else can be added.">
    {#snippet actions()}{#if mode.local}<Button onclick={signOut}>{#snippet icon()}<LogOut />{/snippet}Sign out</Button>{/if}{/snippet}
  </PageHead>
  {#if error && !info}<Card tone="bad" title="Couldn't load the accounts"><p class="muted">{error}</p></Card>{/if}
  {#if info?.broken}<Card tone="bad" title="Accounts can't be changed"><p class="muted">{info.broken}. Repair people.json in the gateway's data folder. Until then, only the first login in CIRRUS_ALLOWED_USERS and the home network password work.</p></Card>{/if}

  {#if yours}
    <Card title="Your account" subtitle="To change its password or codes, sign in with this account.">
      <div class="c-between">{@render about(yours)}<Button size="sm" onclick={() => (openId = yours.id)}>Open</Button></div>
    </Card>
  {/if}
  {#if old.length}
    <Card tone="warn" title="Unused accounts" subtitle="From an older version. They can't sign in." info="Older versions let in every login in CIRRUS_ALLOWED_USERS. If one of these is yours, put its login first there and restart the gateway.">
      <ul class="c-list">{#each old as p (p.id)}<li class="c-between">{@render about(p)}<Button size="sm" variant="danger" label="Remove…" aria-label="Remove {p.name || p.id}" onclick={() => remove(p)}>{#snippet icon()}<Trash2 />{/snippet}</Button></li>{/each}</ul>
    </Card>
  {/if}

  <OwnSignIn onready={() => void load()} />

  {#if info}
    <RulesCard rules={info.rules} people={info.people.filter((p) => !old.includes(p))} change={setRules} local={info.local} shared={info.shared === 'on'} header={info.auth === 'header'} one />
    {#if info.shared !== 'none'}
      <Card tone={info.shared === 'on' && info.people.length ? 'warn' : undefined}>
        <Toggle label="Home network password" hint={info.shared === 'on' ? (info.people.length ? `Opens everything, without a code. Turn it off once your own account works.` : 'The only way in for now, and without a code. Create your account above, then turn this off.') : "Off."} bind:checked={() => info!.shared === 'on', setShared} />
      </Card>
    {/if}
    <PersonDrawer person={opened} {info} {me} one close={() => (openId = '')} save={(p, e, said) => run(() => putPerson(p.id, e), said)} link={() => {}} {reset} {remove} />
  {/if}
  <p class="c-note"><Info size={15} /><span>For SSH and file transfer logins, see <a href="#/accounts">Accounts</a>.</span></p>
</div>
