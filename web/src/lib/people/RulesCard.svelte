<script lang="ts">
  // The sign-in rules, for everyone. Like the table it only says what was
  // chosen: `change` decides what to do with it.
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Toggle from '../components/Toggle.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { names, strongRules, type Person, type Rules } from './people';
  import { Clock, House, KeyRound, Network, ShieldAlert, ShieldCheck, Smartphone } from '../icons';

  let { rules, people, change, local = true, shared = false, header = false, one = false }: {
    rules: Rules; people: Person[]; change: (r: Rules) => void;
    /** The panel has the address where passwords work. */
    local?: boolean;
    shared?: boolean;
    /** A reverse proxy signs people in, not Tailscale. */
    header?: boolean;
    /** The panel is for one person. */
    one?: boolean;
  } = $props();

  const set = <K extends keyof Rules>(k: K, v: Rules[K]) => { if (rules[k] !== v) change({ ...rules, [k]: v }); };
  const strong = $derived(strongRules(rules, shared, local));
  const front = $derived(header ? 'Your sign-in service' : 'Tailscale');
</script>

<Card title="Sign-in rules" subtitle={one ? 'How you can sign in.' : 'These apply to everyone.'}>
  {#snippet actions()}{#if strong}<Badge tone="ok">{#snippet icon()}<ShieldCheck size={12} />{/snippet}Strong setup</Badge>{/if}{/snippet}
  <h3 class="c-eyebrow">Ways to sign in</h3>
  <div class="c-grid" style:--min="240px">
    <div class="way" class:on={rules.tailscale}>
      <div class="top"><IconTile tone="accent" size={34}><Network size={17} /></IconTile><Toggle label={front} bind:checked={() => rules.tailscale, (v) => set('tailscale', v)} /></div>
      <p>{header ? 'No password here. The service in front of the panel says who someone is.' : 'No password. The person is recognised from their own Tailscale sign-in.'}</p>
      <small>Used by {names(people.filter((p) => p.tailscale), 'nobody yet')}</small>
    </div>
    <div class="way" class:on={rules.password && local}>
      <div class="top"><IconTile tone="accent" size={34}><KeyRound size={17} /></IconTile><Toggle label="Password" disabled={!local} bind:checked={() => rules.password && local, (v) => set('password', v)} /></div>
      {#if local}<p>On the panel's own address in your home, for a device that isn't on your tailnet.</p>
      {:else}<p>The panel has no address of its own yet. Set <code>CIRRUS_LOCAL=yes</code> in the server's setup to use passwords.</p>{/if}
      <small>Used by {names(people.filter((p) => p.password), 'nobody yet')}</small>
    </div>
  </div>

  {#if local}
  <h3 class="c-eyebrow">When {one ? 'you use' : 'someone uses'} a password</h3>
  <div class="c-grid" style:--min="400px">
    <div class="tile"><Smartphone size={17} /><div><strong>Ask for a 6-digit code as well</strong><p>From an authenticator app. {front} brings its own second step.</p>
      <Segmented label="Ask for a code" bind:value={() => rules.twoStep, (v) => set('twoStep', v)} options={one ? [{ value: rules.twoStep === 'admins' ? 'admins' : 'everyone', label: 'Always' }, { value: 'optional', label: 'Optional' }] : [{ value: 'everyone', label: 'Everyone' }, { value: 'admins', label: 'Owners and admins' }, { value: 'optional', label: 'Optional' }]} /></div></div>
    <div class="tile"><House size={17} /><div><strong>Where a password works</strong><p>Anywhere else, only {front} gets in.</p>
      <Segmented label="Where a password works" bind:value={() => rules.where, (v) => set('where', v)} options={[{ value: 'home', label: 'Home network' }, { value: 'tailnet', label: 'Home and tailnet' }]} /></div></div>
    <div class="tile"><ShieldAlert size={17} /><div><strong>After 5 wrong tries</strong><p>{rules.wrong === 'lock' ? 'The account is signed out until an owner unlocks it. The only owner waits an hour instead.' : 'The account waits before it can try again.'}</p>
      <Segmented label="After 5 wrong tries" bind:value={() => rules.wrong, (v) => set('wrong', v)} options={[{ value: '5min', label: '5 min wait' }, { value: '1h', label: '1 hour wait' }, ...(one && rules.wrong !== 'lock' ? [] : [{ value: 'lock' as const, label: 'Lock' }])]} /></div></div>
    <div class="tile"><Clock size={17} /><div><strong>Stay signed in for</strong><p>On a device {one ? 'you' : 'they'} chose to trust. Others last 12 hours at most.</p>
      <Segmented label="Stay signed in for" bind:value={() => rules.stayHours, (v) => set('stayHours', v)} options={[{ value: 12, label: '12 hours' }, { value: 168, label: '7 days' }, { value: 720, label: '30 days' }]} /></div></div>
  </div>
  {/if}
  {#if !one}<div class="ask"><Toggle label="When someone new {header ? 'comes through your sign-in service' : 'on my tailnet opens the panel'}, ask me" hint="They see a page saying you have been asked. Say yes and you choose their role." bind:checked={() => rules.askNew, (v) => set('askNew', v)} /></div>{/if}
</Card>

<style>
  h3 { margin: 2px 0 -6px; }
  .way, .tile, .ask { border: 1px solid var(--border); border-radius: 14px; padding: 14px 16px; }
  .way { display: flex; flex-direction: column; gap: 10px; background: var(--surface-2); }
  .way.on { border-color: color-mix(in oklab, var(--accent) 40%, var(--border)); }
  .top { display: flex; align-items: center; gap: 12px; }
  .top :global(label) { flex: 1; font-weight: 600; }
  .way p, .tile p { font-size: 0.867rem; line-height: 1.5; color: var(--text-muted); }
  .way small { margin-top: auto; padding-top: 10px; border-top: 1px solid var(--border); font-size: 0.834rem; color: var(--text-muted); }
  .tile { display: flex; gap: 11px; }
  .tile > :global(svg) { flex: none; margin-top: 3px; color: var(--accent); }
  .tile > div { display: flex; flex-direction: column; align-items: flex-start; gap: 6px; min-width: 0; }
  .tile :global(.seg) { margin-top: 4px; }
  strong { font-size: 0.934rem; font-weight: 600; }
  .ask { border-color: color-mix(in oklab, var(--accent) 35%, var(--border)); background: var(--accent-soft); }
</style>
