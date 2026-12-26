<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import { agentCan, live, needsAgent } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { confirmScan, sendAction } from '../lib/state/actions';
  import { has, mode } from '../lib/api.svelte';
  import { security as sample } from '../lib/demo/data';
  import { clock, fmtAgo, fmtDayTime } from '../lib/time.svelte';
  import { fmtNum } from '../lib/format';
  import { countWords, plural } from '../lib/git/people';
  import { Check, CircleX, Lock, Play, ShieldCheck, TriangleAlert, UserLock } from '../lib/icons';

  const sec = $derived(live.security);
  const missing = $derived(sec?.firewall.filter((f) => !f.ok) ?? []);
  const infected = $derived(sec?.clamav?.infected ?? 0);
  // A scan can run weekly, monthly or only when asked; past a month without one is worth a look.
  const oldScan = $derived(!!sec?.clamav && clock.now - sec.clamav.at.getTime() > 35 * 86_400_000);
  const issues = $derived((missing.length ? 1 : 0) + (infected ? 1 : 0) + (oldScan ? 1 : 0));
  const title = $derived(
    !sec ? 'Nothing reported yet'
      : infected ? countWords(infected, 'infected file was found', 'infected files were found')
        : issues ? countWords(issues, 'thing needs attention', 'things need attention') : 'Nothing needs attention',
  );
  const asleep = $derived(mode.live && power.state !== 'awake');

  /** What a known chain is for; the check itself only knows whether its rule is there. */
  function meaning(chain: string): string {
    if (chain === 'DOCKER-USER') return 'Decides what may reach the ports that containers open.';
    if (/^INPUT/i.test(chain)) return `Decides what may reach ${mode.server} itself.`;
    if (/^OUTPUT|EGRESS/i.test(chain)) return `Decides what ${mode.server} may connect to.`;
    return 'A rule that FIREWALL_CHECKS in host.env asks for.';
  }

  let report = $state<string[] | null>(null);
  let running = $state(false);
  let failed = $state('');

  async function runReport() {
    failed = '';
    if (!mode.live) {
      report = sample.egressTop.map((e) => `${String(Math.round(e.share * 100)).padStart(3)}%  ${e.dest}`);
      return;
    }
    running = true;
    const c = await sendAction({ action: 'egress_report' }, 'Egress report', true);
    running = false;
    if (c?.state === 'done') report = c.output ?? [];
    else failed = `Couldn't get the report: ${c?.error ?? `no answer from ${mode.server}`}`;
  }
</script>

<div class="c-page">
  <PageHead {title} lede={sec ? `Checked ${fmtAgo(power.lastSnapshot)}${asleep ? `, before ${mode.server} went to sleep` : ''}. These checks only read; none of them changes the server.` : `${mode.server} hasn't sent its security checks.`} />

  {#if sec}
    <div class="c-grid" style="--min: 250px">
      <Card>
        <div class="c-row stat">
          <IconTile tone={infected ? 'bad' : sec.clamav && !oldScan ? 'ok' : sec.clamav ? 'warn' : 'neutral'}><ShieldCheck /></IconTile>
          <div class="c-item"><span>Virus scan</span><span>{sec.clamav ? `ClamAV · ${fmtAgo(sec.clamav.at)} · ${fmtNum(sec.clamav.files)} files` : 'No scan in the log. ClamAV may not be set up.'}</span></div>
          {#if sec.clamav}<Badge tone={infected ? 'bad' : 'ok'}>{infected} infected</Badge>{/if}
        </div>
        {#if has('av')}<div><Button size="sm" disabled={!agentCan('av_run') || asleep} title={needsAgent('av_run') ?? (asleep ? `${mode.server} has to be awake` : undefined)} onclick={() => confirmScan()}>{#snippet icon()}<Play />{/snippet}Scan now</Button></div>{/if}
      </Card>
      {#if sec.firewall.length}
        <Card>
          <div class="c-row stat">
            <IconTile tone={missing.length ? 'bad' : 'ok'}><Lock /></IconTile>
            <div class="c-item"><span>Firewall</span><span>{missing.length ? `${plural(missing.length, 'rule')} of ${sec.firewall.length} not found` : `${plural(sec.firewall.length, 'rule')} checked, all in place`}</span></div>
            <Badge tone={missing.length ? 'bad' : 'ok'}>{missing.length ? 'Missing' : 'Intact'}</Badge>
          </div>
        </Card>
      {/if}
      {#if sec.banned !== null}
        <Card>
          <div class="c-row stat">
            <IconTile tone={sec.banned ? 'warn' : 'ok'}><UserLock /></IconTile>
            <div class="c-item"><span>Blocked logins</span><span>fail2ban blocks addresses that keep guessing</span></div>
            <Badge tone={sec.banned ? 'warn' : 'ok'}>{sec.banned} blocked</Badge>
          </div>
        </Card>
      {/if}
    </div>

    {#if sec.firewall.length}
      <Card title="Firewall rules" subtitle="Checked on the server with each report. Nothing here changes a rule." tone={missing.length ? 'bad' : undefined}>
        <ul class="c-list">
          {#each sec.firewall as f (f.chain)}
            <li>
              <div class="c-item"><code>{f.chain}</code><span>{meaning(f.chain)}</span></div>
              <Badge tone={f.ok ? 'ok' : 'bad'}>{#snippet icon()}{#if f.ok}<Check size={12} />{:else}<CircleX size={12} />{/if}{/snippet}{f.ok ? 'Intact' : 'Missing'}</Badge>
            </li>
          {/each}
        </ul>
        {#if missing.length}<p class="c-note c-warn"><TriangleAlert />A missing rule usually means something reloaded the firewall. Put it back on {mode.server} the way it was set up there.</p>{/if}
      </Card>
    {/if}
  {:else}
    <Card><p class="muted">No security checks from {mode.server} yet. They arrive with its next report.</p></Card>
  {/if}

  {#if has('egress')}
    <Card title="Where {mode.server} connects to" subtitle="The outbound report. It runs when you ask, and can take a minute.">
      {#snippet actions()}
        <Button size="sm" disabled={running || asleep || !agentCan('egress_report')} title={needsAgent('egress_report') ?? (asleep ? `${mode.server} has to be awake` : undefined)} onclick={runReport}>
          {#snippet icon()}<Play />{/snippet}{running ? 'Reading the logs…' : report ? 'Run it again' : 'Run the report'}
        </Button>
      {/snippet}
      {#if failed}<p class="c-bad c-small" role="alert">{failed}</p>{/if}
      {#if report}<pre class="c-pre">{report.join('\n') || 'The report is empty.'}</pre>
      {:else}<p class="muted c-small">{asleep ? `${mode.server} is asleep. Wake it to run the report.` : 'Not run yet.'}</p>{/if}
    </Card>
  {/if}

  {#if power.lastSnapshot}<p class="c-note faint">The last report from {mode.server} came {fmtDayTime(power.lastSnapshot)}.</p>{/if}
</div>

<style>.stat { flex-wrap: nowrap; }</style>
