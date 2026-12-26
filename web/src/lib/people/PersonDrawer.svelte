<script lang="ts">
  // Everything about one account that the table has no box for.
  import Drawer from '../components/Drawer.svelte';
  import Button from '../components/Button.svelte';
  import { fmtDay, fmtDayTime, now } from '../time.svelte';
  import { roleLabel, standing, strength, type Person, type PersonEdit, type PeopleInfo } from './people';
  import { KeyRound, Smartphone, Trash2 } from '../icons';

  let { person, info, me, one = false, close, save, link, reset, remove }: {
    person: Person | null; info: PeopleInfo; me: string;
    /** The panel is for one person: no links, no switching off. */
    one?: boolean; close: () => void;
    /** Resolves to whether it worked. */
    save: (p: Person, e: PersonEdit, said: string) => Promise<boolean>;
    link: (p: Person) => void; reset: (p: Person, twoStep: boolean) => void; remove: (p: Person) => void;
  } = $props();

  let name = $state('');
  let login = $state('');
  let ends = $state('');
  let temp = $state('');
  let shownFor = '';
  // Fields follow the person who is open, and what was last saved.
  $effect(() => {
    if (!person) { shownFor = ''; return; }
    const key = JSON.stringify([person.id, person.name, person.tailscale, person.ends]);
    if (key === shownFor) return;
    shownFor = key;
    name = person.name;
    login = person.tailscale;
    ends = person.ends ? new Date(new Date(person.ends).getTime() - 1000).toLocaleDateString('en-CA') : '';
    temp = '';
  });
  const endsNow = $derived(person?.ends ? new Date(new Date(person.ends).getTime() - 1000).toLocaleDateString('en-CA') : '');
  const dirty = $derived(!!person && (name !== person.name || login !== person.tailscale || ends !== endsNow));
  const st = $derived(person ? standing(person, now()) : null);
  const passwords = $derived(info.local && info.rules.password);
</script>

<Drawer bind:open={() => !!person, (v) => { if (!v) close(); }} title={person?.name || person?.id || ''} subtitle={person ? `${person.id} · ${roleLabel(person.role)}` : ''}>
  {#if person}
    <div class="c-stack">
      {#if st}<p class="c-small c-{st.tone}">{st.text}{person.ends && !person.off ? `, ${fmtDay(new Date(person.ends))}` : ''}</p>{/if}
      <dl class="c-facts">
        <div><dt>Added</dt><dd>{fmtDay(new Date(person.created))}</dd></div>
        <div><dt>Last here</dt><dd>{person.lastSeen ? fmtDayTime(new Date(person.lastSeen)) : 'Never'}</dd></div>
        <div><dt>Password</dt><dd>{person.password ? (person.mustChange ? 'Temporary, not changed yet' : 'Set') : person.invited ? `Link sent, until ${fmtDayTime(new Date(person.invited))}` : 'None'}</dd></div>
        <div><dt>Two-step codes</dt><dd>{person.twoStep ? 'On' : 'Off'}</dd></div>
      </dl>
      <form class="c-stack" onsubmit={(e) => { e.preventDefault(); void save(person, { name, tailscale: login, ends }, 'Saved'); }}>
        <label class="c-field">Name<input class="c-input" bind:value={name} maxlength="80" autocomplete="off" /></label>
        <label class="c-field">{info.auth === 'header' ? 'Login your sign-in service gives' : 'Tailscale login'}<input class="c-input mono" bind:value={login} autocomplete="off" autocapitalize="none" spellcheck="false" placeholder="None" />
          {#if person.fromConfig}<small>This login is in CIRRUS_ALLOWED_USERS on the gateway. Taking it out there takes it away here too.</small>{/if}</label>
        {#if person.role !== 'owner'}<label class="c-field">Last day of this account<input class="c-input" type="date" bind:value={ends} /><small>Empty means it doesn't end.</small></label>{/if}
        {#if dirty}<div class="c-end"><Button variant="primary" type="submit">Save</Button></div>{/if}
      </form>

      <h3 class="c-eyebrow">Getting in</h3>
      {#if person.locked}<div class="c-between"><p class="c-small">Locked after five wrong tries.</p><Button size="sm" onclick={() => reset(person, false)}>Unlock</Button></div>{/if}
      {#if passwords}
        {#if !one}<div class="c-between"><p class="c-small c-grow">A link lets them choose {person.password ? 'a new' : 'a'} password.</p><Button size="sm" onclick={() => link(person)}>{#snippet icon()}<KeyRound />{/snippet}Make a link…</Button></div>{/if}
        <form class="c-row" onsubmit={async (e) => { e.preventDefault(); if (await save(person, { password: temp }, 'Temporary password set')) temp = ''; }}>
          <input class="c-input mono c-grow" bind:value={temp} aria-label="A temporary password" placeholder={one ? 'A temporary password' : 'Or a temporary password'} autocomplete="off" spellcheck="false" />
          <Button size="sm" type="submit" disabled={strength(temp).score < 2}>Set it</Button>
        </form>
      {:else}<p class="c-note">{info.local ? 'Passwords are off in your sign-in rules.' : "Passwords need the panel's own address (CIRRUS_LOCAL=yes)."}</p>{/if}
      {#if person.twoStep}<div class="c-between"><p class="c-small c-grow">They lost their phone and their recovery codes?</p><Button size="sm" onclick={() => reset(person, true)}>{#snippet icon()}<Smartphone />{/snippet}Turn off their codes…</Button></div>{/if}
    </div>
  {/if}
  {#snippet footer()}
    {#if person}
      <Button variant="danger" onclick={() => remove(person)}>{#snippet icon()}<Trash2 />{/snippet}Remove…</Button>
      {#if !one}<Button onclick={() => void save(person, { off: !person.off }, person.off ? 'Switched on' : 'Switched off')} disabled={person.id === me}>{person.off ? 'Switch on again' : 'Switch off'}</Button>{/if}
    {/if}
  {/snippet}
</Drawer>
