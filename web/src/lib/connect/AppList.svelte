<script lang="ts">
  // The apps the owner let in, and the keys they made for others.
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import KeyDialog from './KeyDialog.svelte';
  import { connect, disconnect, makeKey, setMay, type ConnectedApp, type May } from '../state/connect.svelte';
  import { ask } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo, fmtDay } from '../time.svelte';
  import { KeyRound } from '../icons';

  let making = $state(false);

  function level(a: ConnectedApp, el: HTMLSelectElement) {
    const may = el.value as May;
    if (may === 'look') return void setMay(a, may);
    el.value = a.may; // until it's confirmed
    ask({
      title: `Give ${a.name} full access?`,
      body: `It can start and stop apps, put ${mode.server} to sleep${connect.account ? ` and run any command as ${connect.account}` : ''}, without asking you first. A model that makes a mistake, or is tricked by text it reads, can do damage.`,
      command: `allow ${a.name} full access`,
      undoNote: 'Change it back here at any time. What it has already done stays done.',
      confirmLabel: 'Allow',
      danger: true,
      changelog: `The app ${a.name} may now do anything`,
      run: () => void setMay(a, 'full'),
    });
  }

  function cut(a: ConnectedApp) {
    ask({
      title: `Disconnect ${a.name}?`,
      body: 'It is cut off now, and any command it is running stops. To use it again, approve it again.',
      command: `disconnect ${a.name}`,
      confirmLabel: 'Disconnect',
      danger: true,
      changelog: `Disconnected the app ${a.name}`,
      run: () => void disconnect(a),
    });
  }
</script>

<Card title="Your apps" subtitle="What they do is saved in Activity.">
  {#snippet actions()}<Button size="sm" onclick={() => (making = true)}>{#snippet icon()}<KeyRound />{/snippet}New key</Button>{/snippet}
  {#if connect.apps.length}
    <div class="c-scroll">
      <table class="c-table">
        <thead><tr><th>App</th><th>Access</th><th>Last used</th><th><span class="sr-only">Disconnect</span></th></tr></thead>
        <tbody>
          {#each connect.apps as a (a.id)}
            <tr>
              <th scope="row">{a.name}
                {#if a.ended}<Badge tone="warn">Ended</Badge>{/if}
                <small>{a.key ? 'Has a key' : 'Signed in'}, since {fmtDay(new Date(a.created))}{a.key && a.expires ? `, ${a.ended ? 'ended' : 'until'} ${fmtDay(new Date(a.expires))}` : ''}</small>
              </th>
              <td><select class="c-input" aria-label="What {a.name} may do" value={a.may} onchange={(e) => level(a, e.currentTarget)}>
                <option value="look">View only</option><option value="full">Full access</option>
              </select></td>
              <td>{a.lastUsed ? fmtAgo(new Date(a.lastUsed)) : 'Never'}</td>
              <td class="r"><Button size="sm" variant="danger" aria-label="Disconnect {a.name}" onclick={() => cut(a)}>Disconnect…</Button></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="muted">None yet. Set one up above, then approve it.</p>
  {/if}
</Card>

<KeyDialog bind:open={making} label="New app key" nameLabel="App name" use="Give it to the app as its bearer token."
  lookAbout="See the state of the server, its apps, backups and disk." {makeKey} />

<style>
  small { display: block; font-weight: 400; font-size: 0.834rem; color: var(--text-muted); }
  select { min-width: 9rem; }
</style>
