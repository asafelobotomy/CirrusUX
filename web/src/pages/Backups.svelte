<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import { has, mode, sleeps } from '../lib/api.svelte';
  import CopyCard from '../lib/backups/CopyCard.svelte';
  import PasswordsCard from '../lib/backups/PasswordsCard.svelte';
  import RestoreCard from '../lib/backups/RestoreCard.svelte';
  import { fmtGb } from '../lib/format';
  import { countWords } from '../lib/git/people';
  import { confirmBackup } from '../lib/state/actions';
  import { agentCan, live, needsAgent } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { clock, fmtAgo, fmtDayTime } from '../lib/time.svelte';
  import { Archive, CircleCheck, Loader, Lock, Play, TriangleAlert } from '../lib/icons';

  const run = $derived(live.lastBackupRun);
  const next = $derived(live.nextBackup ?? live.nextWakes.find((w) => /backup/i.test(w.unit))?.at ?? null);
  const files = $derived([...live.backups].sort((a, b) => b.at.getTime() - a.at.getTime()));
  const open = $derived(files.filter((f) => !f.encrypted));
  const newest = $derived(files[0]);
  // Two missed nights is worth a look; one can be a night it was off.
  const stale = $derived(!!newest && clock.now - newest.at.getTime() > 50 * 3600_000);
  const running = $derived(!!run?.running);
  const title = $derived(
    running ? 'Backing up now' : run && !run.ok ? 'The last backup failed' : !newest ? (run?.ok ? 'The last backup worked' : 'No backups yet')
      : stale ? 'The last backup is old' : 'Backups are up to date',
  );
  const bad = $derived(!running && ((run && !run.ok) || stale));
  let left = $state(false);
</script>

<div class="c-page">
  <PageHead {title} lede="{mode.server}'s system, without your media." info="A full copy of the system{newest?.encrypted ? ', encrypted before it is written' : ''}. Films, music and other media are left out.">
    {#snippet actions()}<Button variant="primary" disabled={power.state !== 'awake' || running || !agentCan('backup_run')} title={needsAgent('backup_run') ?? (power.state === 'awake' ? undefined : `Wake ${mode.server} first`)} onclick={() => confirmBackup()}>{#snippet icon()}<Play />{/snippet}Back up now…</Button>{/snippet}
  </PageHead>

  <Card tone={bad ? 'bad' : undefined}>
    <div class="last">
      <span class:spin={running}><IconTile tone={running ? 'info' : !run && !newest ? 'neutral' : bad ? 'bad' : 'ok'} size={52}>{#if running}<Loader />{:else if bad}<TriangleAlert />{:else if run?.ok || newest}<CircleCheck />{:else}<Archive />{/if}</IconTile></span>
      <div class="c-grow">
        <p class="c-state">{running ? 'Running' : run ? (run.ok ? 'Last backup worked' : 'Last backup failed') : newest ? 'No run in the log' : 'None yet'}</p>
        <p class="muted">{run && !running ? `${fmtAgo(run.end)}${run.sizeGb ? ` · ${fmtGb(run.sizeGb, true)}` : ''}${newest?.encrypted ? ' · encrypted with age' : ''}` : running ? `Started ${fmtAgo(run!.start)}` : newest ? `Newest file: ${fmtDayTime(newest.at)}.` : 'Press Back up now to start.'}</p>
        {#if run && !run.ok && run.summary}<p class="c-bad c-small c-wrap">{run.summary}</p>{/if}
      </div>
      <div class="next"><h2 class="c-eyebrow">Next</h2><strong>{next ? fmtDayTime(next) : running ? 'After this one' : 'Not known'}</strong><span class="c-small muted">{!next ? (running ? 'The time shows when this backup ends.' : 'No schedule found.') : sleeps() ? `${mode.server} wakes for it.` : 'Starts by itself.'}</span></div>
    </div>
  </Card>

  {#if open.length && !left}
    <Card tone="warn">
      <div class="c-row">
        <IconTile tone="warn" size={38}><Lock /></IconTile>
        <div class="c-item"><span>{countWords(open.length, 'backup is', 'backups are')} not encrypted</span><span>Anyone with the backup disk can read {open.length === 1 ? 'it' : 'them'}. {newest?.encrypted ? 'New backups are encrypted. Old ones are removed in time.' : 'To encrypt new ones, set BACKUP_AGE_RECIPIENT on the server.'}</span></div>
        <Button variant="ghost" onclick={() => (left = true)}>Hide</Button>
      </div>
    </Card>
  {/if}

  <Card title="System backups" info="The oldest are deleted once there are more than BACKUP_KEEP (host.env).">
    {#if files.length}
      <div class="c-scroll"><table class="c-table">
        <thead><tr><th scope="col">File</th><th scope="col">Date</th><th scope="col">Size</th><th scope="col">Protection</th></tr></thead>
        <tbody>{#each files as f (f.file)}
          <tr><th scope="row"><code class="c-wrap">{f.file}</code></th><td class="nw">{fmtDayTime(f.at)}</td><td class="mono nw">{fmtGb(f.sizeGb, true)}</td>
            <td>{#if f.encrypted}<Badge tone="ok">{#snippet icon()}<Lock size={12} />{/snippet}Encrypted</Badge>{:else}<Badge tone="warn">{#snippet icon()}<TriangleAlert size={12} />{/snippet}Not encrypted</Badge>{/if}</td></tr>
        {/each}</tbody>
      </table></div>
    {:else}<p class="muted">{running ? 'The first backup is being made.' : 'No backups yet.'}</p>{/if}
  </Card>

  {#if has('backup-copy')}<CopyCard />{/if}
  {#if has('passwords')}<PasswordsCard />{/if}
  {#if has('restore')}<RestoreCard />{:else}
  <Card title="Restore files" subtitle="Run this on the machine that has your key." info="The key that opens a backup (the age identity file) is never put on the server, so restoring happens on another machine.">
    <CodeLine text="age -d -i identity.txt {newest?.encrypted ? newest.file : 'FILE.tar.zst.age'} | tar --zstd -xf - -C /restore/here" label="Copy command" wrap />
  </Card>
  {/if}
</div>

<style>
  .last { display: flex; align-items: center; gap: 20px; flex-wrap: wrap; }
  .last .c-grow { flex-basis: 260px; display: flex; flex-direction: column; gap: 4px; }
  .next { display: flex; flex-direction: column; gap: 3px; padding-left: 20px; border-left: 1px solid var(--border); }
  .spin :global(svg) { animation: spin 1.1s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .nw { white-space: nowrap; }
  @media (max-width: 639px) { .next { padding: 14px 0 0; border: 0; border-top: 1px solid var(--border); width: 100%; } }
  @media (prefers-reduced-motion: reduce) { .spin :global(svg) { animation: none; } }
</style>
