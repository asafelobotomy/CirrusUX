<script lang="ts">
  // The second place backups go to: off until it is filled in.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import Segmented from '../components/Segmented.svelte';
  import { mode } from '../api.svelte';
  import { fmtGb } from '../format';
  import { agentCan, live, needsAgent } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { fmtAgo } from '../time.svelte';
  import { confirmCopyNow, confirmCopyOff, confirmCopySet } from './actions';
  import { copyProblem, type CopySettings } from './copy';

  const c = $derived(live.backupCopy);
  const awake = $derived(power.state === 'awake');
  const why = $derived(needsAgent('backup_copy_set') ?? (awake ? undefined : `Wake ${mode.server} first`));
  let editing = $state(false);
  let kind = $state<'sftp' | 's3'>('sftp');
  let f = $state({ host: '', port: 22, user: '', endpoint: '', region: '', bucket: '', accessKey: '', folder: '', keep: 14 });
  let secret = $state('');
  let tried = $state(false);

  const settings = $derived<CopySettings>(kind === 'sftp'
    ? { kind, host: f.host.trim(), port: Number(f.port), user: f.user.trim(), folder: f.folder.trim(), keep: Number(f.keep) }
    : { kind, endpoint: f.endpoint.trim().replace(/\/$/, ''), region: f.region.trim(), bucket: f.bucket.trim(), accessKey: f.accessKey.trim(), folder: f.folder.trim(), keep: Number(f.keep) });
  // The saved secret is only good for the place it was typed for.
  const hasSecret = $derived(c?.settings.kind === 's3' && c.settings.endpoint === settings.endpoint && c.settings.accessKey === settings.accessKey);
  const problem = $derived(copyProblem(settings, secret.trim(), hasSecret));

  function open() {
    const s = c?.settings;
    if (s) { kind = s.kind; f = { host: s.host ?? '', port: s.port || 22, user: s.user ?? '', endpoint: s.endpoint ?? '', region: s.region ?? '', bucket: s.bucket ?? '', accessKey: s.accessKey ?? '', folder: s.folder ?? '', keep: s.keep }; }
    secret = ''; tried = false; editing = true;
  }
  function save() {
    tried = true;
    if (!problem) confirmCopySet(settings, kind === 's3' ? secret.trim() : '', () => { editing = false; secret = ''; });
  }
</script>

<Card title="Copy off the server" subtitle={c ? `After each backup, to ${c.where}.` : `Backups are only on ${mode.server} itself. A fire or a theft takes them too.`}
  info="Only encrypted backups are sent, and the key that opens them isn't on the server. Whoever runs the other place can't read them.">
  {#if c && !editing}
    <div class="c-row">
      <div class="c-item">
        <span>{c.running ? 'Copying now' : !c.last ? 'Not copied yet' : c.last.ok ? `Last copied ${fmtAgo(c.last.end)}` : `The last copy failed ${fmtAgo(c.last.end)}`}</span>
        {#if c.running}<span>The result shows here when it ends.</span>
        {:else if c.last?.ok}<span>{c.last.copied ? `${c.last.copied} sent (${fmtGb(c.last.bytes / 1e9, true)}). ` : 'Nothing new to send. '}{c.last.kept} there now.</span>
        {:else if c.last?.error}<span class="bad c-wrap">{c.last.error}</span>{/if}
      </div>
      <Button disabled={!!why || c.running} title={why} onclick={confirmCopyNow}>Copy now…</Button>
      <Button variant="ghost" disabled={!!why} title={why} onclick={open}>Change…</Button>
      <Button variant="ghost" disabled={!!why} title={why} onclick={confirmCopyOff}>Stop…</Button>
    </div>
    {#if c.publicKey && !c.last?.ok}
      <div class="key">
        <p>Add this key to <code>~/.ssh/authorized_keys</code> of {c.settings.user} on {c.settings.host}, then press Copy now.</p>
        <CodeLine text={c.publicKey} label="Copy key" wrap />
      </div>
    {/if}
    {#if c.hostKey}<p class="muted c-small c-wrap">{c.settings.host} showed the key <code>{c.hostKey}</code>. Copying stops if that ever changes.</p>{/if}
  {:else if editing}
    <form onsubmit={(e) => { e.preventDefault(); save(); }}>
      <div><Segmented label="Kind of place" bind:value={kind} options={[{ value: 'sftp', label: 'Another machine (SFTP)' }, { value: 's3', label: 'Bucket (S3)' }]} /></div>
      <div class="c-grid" style="--min: 220px">
        {#if kind === 'sftp'}
          <label class="c-field">Address<input class="c-input" bind:value={f.host} placeholder="nas.example.net" autocomplete="off" /></label>
          <label class="c-field">Port<input class="c-input" type="number" min="1" max="65535" bind:value={f.port} /></label>
          <label class="c-field">Account<input class="c-input" bind:value={f.user} placeholder="backups" autocomplete="off" /></label>
        {:else}
          <label class="c-field">Endpoint<input class="c-input" bind:value={f.endpoint} placeholder="https://s3.example.com" autocomplete="off" /></label>
          <label class="c-field">Region, if it needs one<input class="c-input" bind:value={f.region} placeholder="eu-central-1" autocomplete="off" /></label>
          <label class="c-field">Bucket<input class="c-input" bind:value={f.bucket} placeholder="home-backups" autocomplete="off" /></label>
          <label class="c-field">Access key ID<input class="c-input" bind:value={f.accessKey} autocomplete="off" /></label>
          <label class="c-field">Secret access key<input class="c-input" type="password" bind:value={secret} placeholder={hasSecret ? 'Unchanged' : ''} autocomplete="off" /></label>
        {/if}
        <label class="c-field">{kind === 's3' ? 'Folder, if you want one' : 'Folder'}<input class="c-input" bind:value={f.folder} placeholder={mode.server} autocomplete="off" /></label>
        <label class="c-field">Copies to keep (0 for all)<input class="c-input" type="number" min="0" max="1000" bind:value={f.keep} /></label>
      </div>
      {#if tried && problem}<p class="bad c-small" role="alert">{problem}</p>{/if}
      <div class="c-row"><Button type="submit" variant="primary" disabled={!!why} title={why}>Save…</Button><Button variant="ghost" onclick={() => (editing = false)}>Cancel</Button></div>
    </form>
  {:else}
    <div><Button disabled={!!why || !agentCan('backup_copy_set')} title={why} onclick={open}>Choose a place…</Button></div>
  {/if}
</Card>

<style>
  .key, form { display: flex; flex-direction: column; gap: 12px; }
  .key p { margin: 0; }
  .bad { color: var(--bad); }
</style>
