<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import NeedsServer from '../lib/components/NeedsServer.svelte';
  import ReachTable from '../lib/files/ReachTable.svelte';
  import TransferTable from '../lib/files/TransferTable.svelte';
  import WeekChart from '../lib/files/WeekChart.svelte';
  import { panelTransfers, places, serverTransfers } from '../lib/files/api';
  import Dialog from '../lib/components/Dialog.svelte';
  import { toSub, type Drive } from '../lib/files/files';
  import { fm, openFolder } from '../lib/files/manager.svelte';
  import { upload as sendFiles } from '../lib/files/moves.svelte';
  import { merged, sftpHosts, week, wentWrong, type Transfer } from '../lib/files/transfers';
  import { live } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { can, has, mode } from '../lib/api.svelte';
  import { go, toast } from '../lib/state/ui.svelte';
  import { people, sshAllowed } from '../lib/access';
  import { fmtBytes } from '../lib/format';
  import { fmtDay, localMidnight, now } from '../lib/time.svelte';
  import { plural } from '../lib/git/people';
  import { Folder, Lock, SquareTerminal, TriangleAlert, Upload } from '../lib/icons';

  const acc = $derived(live.access);
  const ssh = $derived(acc?.ssh);
  const ftps = $derived(acc?.ftps);
  const awake = $derived(!mode.live || power.state === 'awake');
  const sftpUsers = $derived(ssh ? people(acc).filter((u) => sshAllowed(ssh, u)) : []);
  const port = $derived(ssh?.ports[0] ?? 22);
  const hosts = $derived(sftpHosts(mode.serverHost, mode.setup, mode.live ? location.hostname : ''));
  const sftpURL = (u: string, host: string) => `sftp://${u}@${host.includes(':') && !host.startsWith('[') ? `[${host}]` : host}${port === 22 ? '' : ':' + port}`;

  let list = $state<Transfer[] | null>(null);
  let drives = $state<Drive[]>([]);
  let viewOnly = $state(false);
  let error = $state('');
  $effect(() => {
    const up = awake;
    const files = has('files');
    void (async () => {
      const [mine, theirs] = await Promise.all([
        files ? panelTransfers().catch(() => []) : [],
        up ? serverTransfers().catch((e: Error) => ((error = e.message), [])) : [],
      ]);
      list = merged(mine, theirs);
      if (!up || !files) return;
      const p = await places().catch(() => null);
      drives = p?.drives ?? [];
      viewOnly = !!p?.readOnly;
    })();
  });

  const all = $derived(list ?? []);
  const days = $derived(week(all, now(), localMidnight));
  const today = $derived(all.filter((t) => Date.parse(t.at) >= days[6].start.getTime()));
  const ok = $derived(today.filter((t) => !t.failed));
  const failed = $derived(all.filter((t) => wentWrong(t) && Date.parse(t.at) >= days[0].start.getTime()));
  const busiest = $derived(days.reduce((a, b) => (b.received + b.sent > a.received + a.sent ? b : a)));
  const dayName = (d: Date) => new Intl.DateTimeFormat('en-GB', { weekday: 'long', timeZone: mode.tz }).format(d);
  const title = $derived(list === null ? 'File transfer' : ok.length ? `${plural(ok.length, 'file')} moved today` : failed.length && !days.some((d) => d.files) ? 'Nothing got through this week' : 'Nothing has moved today');

  // Upload picks the files here, asks which folder when there are several,
  // and hands them to the File manager, which shows how far each one is.
  const targets = $derived(viewOnly ? [] : drives.filter((d) => !d.locked));
  const noUpload = $derived(!awake ? `Wake ${mode.server} first` : viewOnly ? `The file manager is view only on ${mode.server} (FILES=read).` : targets.length ? undefined : 'No folder here can be changed.');
  let input = $state<HTMLInputElement>()!;
  let chosen = $state<File[]>([]);
  let asking = $state(false);
  function picked(): void {
    chosen = [...(input.files ?? [])];
    input.value = '';
    if (!chosen.length) return;
    if (targets.length === 1) void upload(targets[0]);
    else asking = true;
  }
  async function upload(to: Drive): Promise<void> {
    asking = false;
    const files = chosen;
    chosen = [];
    await openFolder(to.path);
    if (fm.list?.path !== to.path) return toast(fm.error || `Couldn't open ${to.label}.`, 'warn');
    void sendFiles(files);
    go('file-manager', toSub(to.path));
  }
</script>

<div class="c-page">
  <PageHead {title} lede={ftps ? 'Over SFTP, FTPS or this panel.' : 'Over SFTP or this panel.'}>
    {#snippet actions()}{#if has('files')}
      <Button onclick={() => go('file-manager')}>{#snippet icon()}<Folder />{/snippet}File manager</Button>
      {#if can('files', 'all')}
        <Button variant="primary" disabled={!!noUpload} title={noUpload} onclick={() => input.click()}>{#snippet icon()}<Upload />{/snippet}Upload…</Button>
        <input bind:this={input} type="file" multiple hidden onchange={picked} />
      {/if}
    {/if}{/snippet}
  </PageHead>

  {#if !awake}<NeedsServer what="SFTP and FTPS transfers are" />{/if}
  {#if awake && ssh?.installed && ssh.sftp && ssh.sftpLogs === false}
    <Card tone="warn" title="SFTP transfers aren't recorded">
      <p class="muted">To record them, edit <code>/etc/ssh/sshd_config</code> on {mode.server}: change the <code>Subsystem sftp</code> line to this, then run <code>sudo systemctl reload ssh</code>:</p>
      <CodeLine text="Subsystem sftp internal-sftp -l INFO" label="Copy line" />
    </Card>
  {/if}
  {#if error}<p class="c-note c-warn" role="alert"><TriangleAlert />Couldn't load the server's transfers: {error}</p>{/if}

  <div class="over">
    <Card title="This week" subtitle={busiest.files ? `Busiest: ${dayName(busiest.start)}, ${fmtBytes(busiest.received + busiest.sent, true)}.` : 'Nothing in the last 7 days.'}><WeekChart {days} /></Card>
    <div class="stats">
      <Card><div class="c-stat"><h3 class="c-eyebrow">Today</h3><strong>{plural(ok.length, 'file')}</strong><span>{ok.filter((t) => t.received).length} received, {ok.filter((t) => !t.received).length} sent</span></div></Card>
      <Card><div class="c-stat"><h3 class="c-eyebrow">Moved today</h3><strong>{fmtBytes(ok.reduce((n, t) => n + t.bytes, 0), true, true)}</strong><span>{ok.length ? `By ${[...new Set(ok.map((t) => t.who))].slice(0, 3).join(', ')}` : 'Nothing yet'}</span></div></Card>
      <Card><div class="c-stat"><h3 class="c-eyebrow">This week</h3><strong>{fmtBytes(days.reduce((n, d) => n + d.received + d.sent, 0), true, true)}</strong><span>In {plural(days.reduce((n, d) => n + d.files, 0), 'file')} since {fmtDay(days[0].start)}</span></div></Card>
      <Card tone={failed.length ? 'bad' : undefined}><div class="c-stat"><h3 class="c-eyebrow">Failed this week</h3><strong>{failed.length ? plural(failed.length, 'transfer') : 'None'}</strong><span class="c-wrap">{failed.length ? failed[0].path.split('/').pop() : 'Everything got through'}</span></div></Card>
    </div>
  </div>

  {#if list}<TransferTable {list} note="As far back as the server's log goes." />{:else}<p class="muted">Loading…</p>{/if}
  {#if drives.length}<ReachTable {drives} access={acc} />{/if}

  {#if !acc || !ssh}
    <Card title="SFTP and FTPS"><p class="muted">To see these, set <code>ACCESS=yes</code> in <code>/etc/cirrusux/helper.env</code> on {mode.server}.</p></Card>
  {:else}
    <div class="c-grid" style:--min="340px">
      <Card>
        <div class="c-between"><h2>SFTP <Badge tone={!ssh.installed || !ssh.sftp ? 'neutral' : ssh.running ? 'ok' : 'bad'}>{!ssh.installed || !ssh.sftp ? 'Not set up' : ssh.running ? 'On' : 'Stopped'}</Badge></h2>
          {#if mode.terminal && sftpUsers.length && can('terminal', 'allowed')}<Button size="sm" onclick={() => go('terminal', 'sftp/' + sftpUsers[0].name)}>{#snippet icon()}<SquareTerminal />{/snippet}Open here</Button>{/if}</div>
        {#if !ssh.installed || !ssh.sftp}<p class="muted">{ssh.installed ? 'sshd has no SFTP subsystem.' : "OpenSSH server isn't installed."}</p>
        {:else if sftpUsers.length}
          {#each sftpUsers as u (u.name)}{#each hosts as h (h)}<CodeLine text={sftpURL(u.name, h)} label="Copy address" />{/each}{/each}
          <p class="c-small muted">{hosts.length > 1 ? `Use ${hosts[1]}, the address this page is open on, where the name ${hosts[0]} isn't found. ` : ''}Over SSH, port {port}. Same logins and keys as <a href="#/accounts">Accounts</a>. Works with FileZilla, WinSCP, Cyberduck and <code>sftp</code>.</p>
        {:else}<p class="muted">No account may log in over SSH yet: add a key on the <a href="#/accounts">Accounts</a> page.</p>{/if}
      </Card>
      <Card tone={ftps && (ftps.tls !== 3 || ftps.anonymous) ? 'bad' : undefined}>
        <h2>FTPS <Badge tone={!ftps ? 'neutral' : ftps.running ? 'ok' : 'bad'}>{!ftps ? 'Not set up' : ftps.running ? 'On' : 'Stopped'}</Badge></h2>
        {#if !ftps}<p class="muted">For scanners and cameras without SFTP. To add it, set <code>FTPS_USER</code> and <code>FTPS_HOME</code> in host.env and run <code>sudo cirrusux-setup apply ftps</code>.</p>
        {:else}
          {#if ftps.tls !== 3}<p class="c-bad">Passwords and files can be sent unencrypted. Run <code>sudo cirrusux-setup apply ftps</code> to fix this.</p>{/if}
          {#if ftps.anonymous}<p class="c-bad">Anyone can log in without a password. Run <code>sudo cirrusux-setup apply ftps</code> to stop this.</p>{/if}
          {#if ftps.userSet}<CodeLine text="ftpes://{ftps.user}@{mode.serverHost}" label="Copy address" />{:else}<p class="muted">Set its password on the server: <code>sudo cirrusux-setup ftps-passwd</code>.</p>{/if}
          <p class="c-small muted">{ftps.tls === 3 ? 'TLS required, port 21.' : 'Port 21.'}{ftps.passivePorts ? ` Data on ports ${ftps.passivePorts.replace(' ', ' to ')}.` : ''} For scanners and cameras.</p>
          {#if ftps.certSha256}<details class="c-small muted"><summary>Fingerprint starts <code>{ftps.certSha256.slice(0, 11)}</code>, ends <code>{ftps.certSha256.slice(-5)}</code></summary><p>Your app asks about the certificate the first time. Accept it only if it shows <code class="c-wrap">{ftps.certSha256}</code></p></details>{/if}
        {/if}
      </Card>
    </div>
  {/if}
  <p class="c-note"><Lock />Plain FTP isn't offered: it sends passwords unencrypted.</p>
</div>

<Dialog bind:open={asking} label="Where to upload">
  <h2>Upload {plural(chosen.length, 'file')} to…</h2>
  <div class="to">{#each targets as d (d.path)}<Button onclick={() => void upload(d)}>{#snippet icon()}<Folder />{/snippet}{d.label}<code>{d.path}</code></Button>{/each}</div>
  <div class="c-row end"><Button variant="ghost" onclick={() => (asking = false)}>Cancel</Button></div>
</Dialog>

<style>
  .to { display: flex; flex-direction: column; align-items: stretch; gap: var(--space-2); margin: var(--space-4) 0; }
  .to code { margin-left: 8px; font-weight: 400; color: var(--text-muted); }
  .end { justify-content: flex-end; }
  .over { display: grid; grid-template-columns: minmax(0, 7fr) minmax(0, 10fr); gap: var(--space-4); }
  .stats { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-4); }
  @media (max-width: 1099px) { .over { grid-template-columns: minmax(0, 1fr); } }
  h2 { font-size: 1.067rem; display: flex; align-items: center; gap: 9px; }
  summary { cursor: pointer; }
</style>
