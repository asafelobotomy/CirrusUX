<script lang="ts">
  // The password CirrusUX made for signing in to an app: shown once, here,
  // and replaced here. It is held by this dialog alone and gone with it.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import Dialog from '../components/Dialog.svelte';
  import { Eye, KeyRound, TriangleAlert } from '../icons';
  import { isOwner, mode } from '../api.svelte';
  import { agentCan, needsAgent } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { runningJob } from '../state/store.svelte';
  import { toast } from '../state/ui.svelte';
  import { confirmNewPassword, loginOf, showPassword } from '../state/vault.svelte';
  import { fmtDay } from '../time.svelte';

  let { app }: { app: { id: string; name: string } } = $props();

  const login = $derived(loginOf(app.id));
  let step = $state<'' | 'ask' | 'getting' | 'shown'>('');
  let got = $state<{ user: string; password: string } | null>(null);
  let open = $state(false);
  $effect(() => {
    if (!open) { step = ''; got = null; }
  });

  const blocked = $derived(
    runningJob(app.id) ? 'Wait for the job to finish' : mode.live && power.state !== 'awake' ? `${mode.server} is asleep: wake it first` : '',
  );

  async function show() {
    step = 'getting';
    try {
      got = await showPassword(app.id);
      step = 'shown';
    } catch (e) {
      open = false;
      toast((e as Error).message, 'warn');
    }
  }
</script>

{#if login && isOwner()}
  <Card title="Its password" subtitle={login.shown ? `Shown on ${fmtDay(new Date(login.shown))}. It can't be shown again.` : 'CirrusUX made one. You can see it once.'} tone={login.shown ? undefined : 'warn'}>
    <div class="c-row">
      {#if !login.shown}<Button variant="primary" disabled={!!blocked || !agentCan('vault_show')} title={blocked || needsAgent('vault_show')} onclick={() => { step = 'ask'; open = true; }}>{#snippet icon()}<Eye />{/snippet}Show password…</Button>{/if}
      <Button disabled={!!blocked || !agentCan('app_password')} title={blocked || needsAgent('app_password')} onclick={() => confirmNewPassword(app)}>{#snippet icon()}<KeyRound />{/snippet}New password…</Button>
    </div>
  </Card>
{/if}

<Dialog bind:open label="{app.name}'s password" keep={step === 'getting' || step === 'shown'}>
  <div class="c-stack">
    {#if step === 'shown' && got}
      <h2>{app.name}'s password</h2>
      <p class="c-note c-warn"><TriangleAlert /><span>Save it now, in your password manager. It isn't shown again.</span></p>
      {#if got.user}<div class="c-field"><span>User name</span><CodeLine text={got.user} label="Copy user name" /></div>{/if}
      <div class="c-field"><span>Password</span><CodeLine text={got.password} label="Copy password" wrap /></div>
      <div class="c-row end"><Button variant="primary" onclick={() => (open = false)}>I've saved it</Button></div>
    {:else}
      <h2>Show {app.name}'s password?</h2>
      <p>This is the only time you can see it. Have your password manager ready. If you lose it, make a new one here.</p>
      <div class="c-row end">
        <Button disabled={step === 'getting'} onclick={() => (open = false)}>Cancel</Button>
        <Button variant="primary" busy={step === 'getting'} onclick={() => void show()}>Show password</Button>
      </div>
    {/if}
  </div>
</Dialog>

<style>
  h2 { font-size: 1.2rem; font-weight: 600; }
  .end { justify-content: flex-end; }
</style>
