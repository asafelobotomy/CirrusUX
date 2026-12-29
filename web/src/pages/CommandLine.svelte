<script lang="ts">
  // The cirrusux command line tool (docs/CLI.md): how to sign it in, and
  // the keys it has. Owners only.
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import KeyDialog from '../lib/connect/KeyDialog.svelte';
  import { cli, loadCLI, makeCLIKey, removeKey, setKeyMay, type CLIKey } from '../lib/state/cli.svelte';
  import type { May } from '../lib/state/connect.svelte';
  import { ask } from '../lib/state/ui.svelte';
  import { isOwner, mode } from '../lib/api.svelte';
  import { fmtAgo, fmtDay } from '../lib/time.svelte';
  import { KeyRound, Lock, Trash2 } from '../lib/icons';

  let making = $state(false);
  $effect(() => {
    if (isOwner()) void loadCLI();
  });

  function level(k: CLIKey, el: HTMLSelectElement) {
    const may = el.value as May;
    if (may === 'look') return void setKeyMay(k, may);
    el.value = k.may; // until it's confirmed
    ask({
      title: `Give ${k.name} full access?`,
      body: `Whoever has this key can then change anything on ${mode.server}, except sign-in settings.`,
      command: `allow ${k.name} full access`,
      undoNote: 'Change it back here at any time. What it has already done stays done.',
      confirmLabel: 'Allow',
      danger: true,
      changelog: `The command line key ${k.name} now has full access`,
      run: () => void setKeyMay(k, 'full'),
    });
  }

  function remove(k: CLIKey) {
    ask({
      title: `Remove ${k.name}?`,
      body: 'It stops working now. An action it already started still finishes. To use the tool there again, sign in again.',
      command: `remove the key ${k.name}`,
      confirmLabel: 'Remove',
      danger: true,
      changelog: `Removed the command line key ${k.name}`,
      run: () => void removeKey(k),
    });
  }
</script>

<div class="c-page">
  <PageHead title="Command line" lede="Use {mode.server} from a terminal or a script, with cirrusux." />

  {#if !isOwner()}
    <Card><p class="c-note"><Lock /><span>Only the panel's owner can use the command line.</span></p></Card>
  {:else if cli.loaded}
    <Card title="Sign in" subtitle="Run this on your computer, then approve it in the browser."
      info="The tool is a single file, already on the machine that runs this panel: /usr/local/bin/cirrusux. Copy it to another Linux computer with the same kind of processor to use it there.">
      <CodeLine text="cirrusux login {cli.url}" label="Copy command" wrap />
      <p class="muted">No cirrusux on that computer yet? <a href="https://github.com/asafelobotomy/CirrusUX/releases/latest" target="_blank" rel="noopener noreferrer">Download it</a> for Linux, macOS or Windows.</p>
      {#if cli.fingerprint}
        <p class="muted">The tool shows this address's certificate fingerprint. Continue only if it's the same:</p>
        <CodeLine text={cli.fingerprint} label="Copy fingerprint" wrap />
      {/if}
    </Card>

    <Card title="Keys" subtitle="Changes made with them are saved in Activity."
      info="Signing in makes a key for that computer. It ends after 30 days without use. For a script, or a computer without a browser, create one here.">
      {#snippet actions()}<Button size="sm" onclick={() => (making = true)}>{#snippet icon()}<KeyRound />{/snippet}New key</Button>{/snippet}
      {#if cli.keys.length}
        <div class="c-scroll">
          <table class="c-table">
            <thead><tr><th>Name</th><th>Access</th><th>Last used</th><th><span class="sr-only">Remove</span></th></tr></thead>
            <tbody>
              {#each cli.keys as k (k.id)}
                <tr>
                  <th scope="row">{k.name}
                    {#if k.ended}<Badge tone="warn">Ended</Badge>{/if}
                    <small>{k.signedIn ? 'Signed in' : 'Created'} {fmtDay(new Date(k.created))}{k.expires && !k.signedIn ? `, ${k.ended ? 'ended' : 'until'} ${fmtDay(new Date(k.expires))}` : ''}</small>
                  </th>
                  <td><select class="c-input" aria-label="Access of {k.name}" value={k.may} onchange={(e) => level(k, e.currentTarget)}>
                    <option value="look">View only</option><option value="full">Full access</option>
                  </select></td>
                  <td>{k.lastUsed ? fmtAgo(new Date(k.lastUsed)) : 'Never'}</td>
                  <td class="r"><Button size="sm" variant="danger" label="Remove…" aria-label="Remove {k.name}" onclick={() => remove(k)}>{#snippet icon()}<Trash2 />{/snippet}</Button></td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <p class="muted">No keys yet. Sign in from a computer to add one.</p>
      {/if}
    </Card>
    <KeyDialog bind:open={making} label="New command line key" nameLabel="Name" use="Give it to cirrusux login --key, or set it as CIRRUSUX_TOKEN."
      lookAbout="See status, apps, backups, repositories, builds and Activity. No logs, files, code or conversations, and no changes." makeKey={makeCLIKey} />
  {/if}
</div>

<style>
  small { display: block; font-weight: 400; font-size: 0.834rem; color: var(--text-muted); }
  select { min-width: 9rem; }
</style>
