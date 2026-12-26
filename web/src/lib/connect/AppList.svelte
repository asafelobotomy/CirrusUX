<script lang="ts">
  // The apps the owner let in, and the keys they made for others.
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import KeyDialog from './KeyDialog.svelte';
  import { connect, disconnect, setMay, type ConnectedApp, type May } from '../state/connect.svelte';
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
      title: `Let ${a.name} do anything?`,
      body: `The model in it can then start and stop apps, put ${mode.server} to sleep${connect.account ? ` and run any command as ${connect.account}` : ''}, without this panel asking you first. A model that gets it wrong, or is tricked by text it reads, can do damage.`,
      command: `allow ${a.name} full access`,
      undoNote: 'You can take it back here at any time. What it has done by then stays done.',
      confirmLabel: 'Let it',
      danger: true,
      changelog: `The app ${a.name} may now do anything`,
      run: () => void setMay(a, 'full'),
    });
  }

  function cut(a: ConnectedApp) {
    ask({
      title: `Disconnect ${a.name}?`,
      body: 'It is refused from now on, and a command it has running is stopped. To use it again, let it in again.',
      command: `disconnect ${a.name}`,
      confirmLabel: 'Disconnect',
      danger: true,
      changelog: `Disconnected the app ${a.name}`,
      run: () => void disconnect(a),
    });
  }
</script>

<Card title="Apps you let in" subtitle="Everything they do is written down in Activity with the app's name.">
  {#snippet actions()}<Button size="sm" onclick={() => (making = true)}>{#snippet icon()}<KeyRound />{/snippet}Make a key</Button>{/snippet}
  {#if connect.apps.length}
    <div class="c-scroll">
      <table class="c-table">
        <thead><tr><th>App</th><th>It may</th><th>Last used</th><th><span class="sr-only">Disconnect</span></th></tr></thead>
        <tbody>
          {#each connect.apps as a (a.id)}
            <tr>
              <th scope="row">{a.name}
                {#if a.ended}<Badge tone="warn">Ended</Badge>{/if}
                <small>{a.key ? 'Has a key' : 'Signed in'}, since {fmtDay(new Date(a.created))}{a.key && a.expires ? `, ${a.ended ? 'ended' : 'until'} ${fmtDay(new Date(a.expires))}` : ''}</small>
              </th>
              <td><select class="c-input" aria-label="What {a.name} may do" value={a.may} onchange={(e) => level(a, e.currentTarget)}>
                <option value="look">Only look</option><option value="full">Do anything</option>
              </select></td>
              <td>{a.lastUsed ? fmtAgo(new Date(a.lastUsed)) : 'Never'}</td>
              <td class="r"><Button size="sm" variant="danger" aria-label="Disconnect {a.name}" onclick={() => cut(a)}>Disconnect…</Button></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="muted">None yet. Set one up as shown above; it appears here once you let it in.</p>
  {/if}
</Card>

<KeyDialog bind:open={making} />

<style>
  small { display: block; font-weight: 400; font-size: 0.834rem; color: var(--text-muted); }
  select { min-width: 9rem; }
</style>
