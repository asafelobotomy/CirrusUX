<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import { mode, sleeps } from '../lib/api.svelte';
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
      : stale ? 'The newest backup is getting old' : 'Backups are up to date',
  );
  const bad = $derived(!running && ((run && !run.ok) || stale));
  let left = $state(false);
</script>

<div class="c-page">
  <PageHead {title} lede="A full copy of {mode.server}'s system{next ? `, next ${fmtDayTime(next)}` : ''}{newest?.encrypted ? ', encrypted before it is written' : ''}. Your media isn't in it.">
    {#snippet actions()}<Button variant="primary" disabled={power.state !== 'awake' || running || !agentCan('backup_run')} title={needsAgent('backup_run') ?? (power.state === 'awake' ? undefined : `${mode.server} has to be awake`)} onclick={() => confirmBackup()}>{#snippet icon()}<Play />{/snippet}Back up now…</Button>{/snippet}
  </PageHead>

  <Card tone={bad ? 'bad' : undefined}>
    <div class="last">
      <span class:spin={running}><IconTile tone={running ? 'info' : !run && !newest ? 'neutral' : bad ? 'bad' : 'ok'} size={52}>{#if running}<Loader />{:else if bad}<TriangleAlert />{:else if run?.ok || newest}<CircleCheck />{:else}<Archive />{/if}</IconTile></span>
      <div class="c-grow">
        <p class="c-state">{running ? 'A backup is being written' : run ? (run.ok ? 'The last one worked' : 'The last one failed') : newest ? 'No run in the log' : 'Nothing has run yet'}</p>
        <p class="muted">{run && !running ? `${fmtAgo(run.end)}${run.sizeGb ? ` · ${fmtGb(run.sizeGb, true)}` : ''}${newest?.encrypted ? ' · encrypted with age' : ''}` : running ? `Started ${fmtAgo(run!.start)}` : newest ? `The newest file is from ${fmtDayTime(newest.at)}.` : 'Press Back up now for the first one.'}</p>
        {#if run && !run.ok && run.summary}<p class="c-bad c-small c-wrap">{run.summary}</p>{/if}
      </div>
      <div class="next"><h2 class="c-eyebrow">Next</h2><strong>{next ? fmtDayTime(next) : 'Not known'}</strong><span class="c-small muted">{!next ? 'No backup timer was found.' : sleeps() ? `${mode.server} wakes for it, then sleeps again.` : 'It starts by itself.'}</span></div>
    </div>
  </Card>

  {#if open.length && !left}
    <Card tone="warn">
      <div class="c-row">
        <IconTile tone="warn" size={38}><Lock /></IconTile>
        <div class="c-item"><span>{countWords(open.length, 'backup is', 'backups are')} not encrypted</span><span>{open.length === 1 ? `It was written ${fmtDayTime(open[0].at)}` : `The newest was written ${fmtDayTime(open[0].at)}`}. Anyone who can read the backup disk can read {open.length === 1 ? 'it' : 'them'}. {newest?.encrypted ? 'New ones are encrypted, and old ones go by themselves once enough newer ones are kept.' : 'To encrypt new ones, set BACKUP_AGE_RECIPIENT on the server.'}</span></div>
        <Button variant="ghost" onclick={() => (left = true)}>Leave it</Button>
      </div>
    </Card>
  {/if}

  <Card title="System backups" subtitle="Newest first. The oldest go by themselves once there are more than BACKUP_KEEP.">
    {#if files.length}
      <div class="c-scroll"><table class="c-table">
        <thead><tr><th scope="col">Archive</th><th scope="col">Written</th><th scope="col">Size</th><th scope="col">Protection</th></tr></thead>
        <tbody>{#each files as f (f.file)}
          <tr><th scope="row"><code class="c-wrap">{f.file}</code></th><td class="nw">{fmtDayTime(f.at)}</td><td class="mono nw">{fmtGb(f.sizeGb, true)}</td>
            <td>{#if f.encrypted}<Badge tone="ok">{#snippet icon()}<Lock size={12} />{/snippet}Encrypted</Badge>{:else}<Badge tone="warn">{#snippet icon()}<TriangleAlert size={12} />{/snippet}Not encrypted</Badge>{/if}</td></tr>
        {/each}</tbody>
      </table></div>
    {:else}<p class="muted">No archives yet.</p>{/if}
  </Card>

  <Card title="Getting files back" subtitle="Restoring happens on another machine. The key that opens a backup is never put on the server.">
    <p class="c-small muted">On a machine that holds the age identity file:</p>
    <CodeLine text="age -d -i identity.txt {newest?.encrypted ? newest.file : 'FILE.tar.zst.age'} | tar --zstd -xf - -C /restore/here" label="Copy the command" wrap />
  </Card>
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
