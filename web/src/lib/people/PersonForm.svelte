<script lang="ts">
  // Everything about a new person, kept in `draft`: nothing is saved here.
  import Card from '../components/Card.svelte';
  import Areas from './Areas.svelte';
  import Choices from './Choices.svelte';
  import { idFrom, idProblem, ROLES, strength, type Draft, type Login, type Role, type RolePerms, type Rules } from './people';
  import { Smartphone } from '../icons';

  let { draft = $bindable(), roles, rules, taken, logins = [], drives = [], local = true, header = false, later = 'when you add them' }: {
    draft: Draft; roles: RolePerms; rules: Rules;
    /** Sign-in names in use. */
    taken: string[];
    /** Tailnet people to pick from. */
    logins?: Login[];
    drives?: string[]; local?: boolean; header?: boolean;
    /** When the link will be shown. */
    later?: string;
  } = $props();
  const uid = $props.id();
  let touched = $state(false);
  const problem = $derived(idProblem(draft.id, taken));
  const who = $derived(draft.name.trim() || 'They');
  const needsCode = $derived(rules.twoStep === 'everyone' || (rules.twoStep === 'admins' && (draft.role === 'admin' || draft.role === 'owner')));
  const passwords = $derived(local && rules.password);
  const service = $derived(header ? 'your sign-in service' : 'Tailscale');
  const today = new Date().toLocaleDateString('en-CA');
  const pw = $derived(strength(draft.password));
</script>

<Card title="Who they are">
  <div class="c-grid" style:--min="240px">
    <label class="c-field">Name<input class="c-input" bind:value={draft.name} maxlength="80" autocomplete="off" oninput={() => { if (!touched) draft.id = idFrom(draft.name); }} /></label>
    <label class="c-field">Sign-in name<input class="c-input mono" bind:value={draft.id} maxlength="32" autocomplete="off" autocapitalize="none" spellcheck="false" oninput={() => (touched = true)} aria-invalid={!!problem} aria-describedby="{uid}-id" />
      <small id="{uid}-id" class:c-warn={problem}>{problem || "Lower-case letters and digits. Can't be changed later."}</small></label>
  </div>
</Card>

<Card title="How they sign in" subtitle="Tick one or both.">
  <label class="tick"><input type="checkbox" bind:checked={draft.useTailscale} /><span><strong>{header ? 'Your sign-in service' : 'Tailscale'}</strong><small>{header ? 'The login it gives for them. No password here.' : 'Pick their login from your tailnet. No password needed.'}</small></span></label>
  {#if draft.useTailscale}
    <div class="sub">
      <label class="c-field">Their login<input class="c-input mono" bind:value={draft.tailscale} list="{uid}-l" placeholder="sam@example.com" autocomplete="off" autocapitalize="none" spellcheck="false" /></label>
      <datalist id="{uid}-l">{#each logins as l}<option value={l.login}>{l.name}</option>{/each}</datalist>
      {#if !rules.tailscale}<p class="c-small c-warn">Signing in with {service} is off in your sign-in rules.</p>{/if}
    </div>
  {/if}
  <label class="tick"><input type="checkbox" bind:checked={draft.usePassword} disabled={!passwords} /><span><strong>Password</strong><small>{passwords ? "For devices that aren't on your tailnet." : local ? 'Passwords are off in your sign-in rules.' : "Needs the panel's own address (CIRRUS_LOCAL=yes)."}</small></span></label>
  {#if draft.usePassword}
    <div class="sub c-stack">
      <label class="tick"><input type="radio" name="{uid}-how" value="link" bind:group={draft.how} /><span><strong>Send them a link to choose their own password</strong><small>You never see it. The link works once, for 48 hours. You get it {later}.</small></span></label>
      <label class="tick"><input type="radio" name="{uid}-how" value="temporary" bind:group={draft.how} /><span><strong>Set a temporary password myself</strong><small>They must change it at first sign-in.</small></span></label>
      {#if draft.how === 'temporary'}
        <label class="c-field">Temporary password<input class="c-input mono" bind:value={draft.password} autocomplete="off" spellcheck="false" /><small class:c-warn={pw.score === 1}>{pw.word} At least 12 characters.</small></label>
      {/if}
    </div>
    {#if needsCode}<p class="c-note"><Smartphone size={15} />Your sign-in rules ask for a code as well. {who === 'They' ? 'They set' : `${who} sets`} up an authenticator app the first time they sign in, and {who === 'They' ? 'get' : 'gets'} recovery codes then.</p>{/if}
  {/if}
</Card>

<Card title="What they may do" subtitle="Start from a role, then adjust.">
  <Choices label="Role" value={draft.role} pick={(v) => Object.assign(draft, { role: v as Role, perms: {} })} options={ROLES.map((r) => ({ value: r.id, label: r.label, hint: r.long }))} />
  <Areas role={draft.role} perms={draft.perms} {roles} change={(p) => (draft.perms = p)} folders={draft.folders} setFolders={(f) => (draft.folders = f)} {drives} />
</Card>

{#if draft.role !== 'owner'}
  <Card>
    <label class="tick"><input type="checkbox" checked={!!draft.ends} onchange={(e) => (draft.ends = e.currentTarget.checked ? new Date(Date.now() + 7 * 86_400_000).toLocaleDateString('en-CA') : '')} /><span><strong>This account ends on a date</strong><small>Good for a guest. It is switched off, not deleted.</small></span></label>
    {#if draft.ends}<div class="sub"><label class="c-field">Last day<input class="c-input" type="date" min={today} bind:value={draft.ends} /></label></div>{/if}
  </Card>
{/if}

<style>
  .tick { display: flex; align-items: flex-start; gap: 11px; }
  .tick input { flex: none; width: 17px; height: 17px; margin: 3px 0 0; accent-color: var(--accent); }
  .tick span { display: flex; flex-direction: column; gap: 1px; }
  .tick strong { font-size: 0.934rem; font-weight: 600; }
  .tick small { font-size: 0.867rem; color: var(--text-muted); line-height: 1.45; }
  .sub { padding: 14px 16px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
  .sub .c-field { max-width: 420px; }
</style>
