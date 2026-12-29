<script lang="ts">
  // The server's own key for the AUR. Only the public half leaves it.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import { createAurKey, deleteAurKey, getAurKey, type AurKey } from './aur';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo } from '../time.svelte';

  let key = $state.raw<AurKey | null>(null);
  $effect(() => { getAurKey().then((k) => (key = k), () => {}); });

  const run = (what: () => Promise<AurKey | null>, done: string) => {
    if (!mode.live) return toast('Demo: nothing changed', 'info');
    what().then((k) => { key = k; toast(done, 'ok'); }, (e) => toast(String(e?.message ?? e), 'warn'));
  };
  function create() {
    const again = !!key;
    ask({
      title: again ? 'Replace the AUR key?' : 'Create an AUR key?',
      body: again
        ? "The old key is deleted here, so submitting stops until you add the new one to your AUR account. Remove the old one there."
        : 'The server makes its own SSH key and keeps it out of backups. Whoever controls this server can then submit as you.',
      command: again ? 'replace_aur_key' : 'create_aur_key',
      confirmLabel: again ? 'Replace' : 'Create key',
      undoNote: again ? undefined : 'Delete the key here at any time.',
      changelog: again ? "Replaced this server's key for the AUR" : "Created this server's key for the AUR",
      run: () => run(createAurKey, again ? 'Key replaced' : 'Key created'),
    });
  }
  function remove() {
    ask({
      title: 'Delete the AUR key?',
      body: "This server can't submit packages any more. Remove the key from your AUR account too.",
      command: 'delete_aur_key', confirmLabel: 'Delete', danger: true,
      changelog: "Deleted this server's key for the AUR",
      run: () => run(deleteAurKey, 'Key deleted'),
    });
  }
</script>

<Card title="AUR key" subtitle="Lets this server submit packages you confirm." info="Used only to submit AUR packages from a release, over SSH to aur.archlinux.org. The private half never leaves this server and is never shown.">
  {#if key}
    <p>Add this line to SSH Public Key under My Account on <a href="https://aur.archlinux.org/" target="_blank" rel="noreferrer noopener">aur.archlinux.org</a>, on a line of its own.</p>
    <CodeLine text={key.line} />
    <p class="muted c-small"><code class="c-wrap">{key.fingerprint}</code> · made {fmtAgo(new Date(key.created))}</p>
    <div class="c-row"><Button onclick={create}>Replace…</Button><Button variant="danger" onclick={remove}>Delete…</Button></div>
  {:else}
    <Button onclick={create}>Create key…</Button>
  {/if}
</Card>

<style>
  p { margin: 0 0 8px; }
  p.muted { margin-top: 8px; }
</style>
