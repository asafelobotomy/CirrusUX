<script lang="ts">
  // The one-time link, shown once.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import { fmtDayTime } from '../time.svelte';
  let { link = $bindable(null) }: { link: { name: string; url: string; expires: string } | null } = $props();
</script>

<Dialog bind:open={() => !!link, (v) => { if (!v) link = null; }} label="A link to pass on">
  {#if link}
    <h2>A link for {link.name}</h2>
    <p class="muted">With it they choose their own password. It works once, until {fmtDayTime(new Date(link.expires))}, and it isn't shown again. Send it to nobody else: whoever opens it first gets the account.</p>
    <CodeLine text={link.url} label="Copy the link" />
    <p class="c-note">It opens on your home network. The browser warns about the certificate the first time, because the panel makes its own.</p>
    <div class="c-end end"><Button variant="primary" onclick={() => (link = null)}>Done</Button></div>
  {/if}
</Dialog>

<style>.end { justify-content: flex-end; }</style>
