<script lang="ts">
  // Under a clone address that has the panel's own certificate: git refuses
  // it ("self-signed certificate"), so say what works (docs/GIT.md, Cloning).
  import { TriangleAlert } from '../icons';
  import type { Repo } from './api';
  let { repo }: { repo: Repo } = $props();
</script>

{#if repo.cloneOwnCert}
  <p class="c-note"><TriangleAlert /><span>git won't trust this address: the panel made its certificate itself. Clone with the <a class="c-link" href="#/command-line">command line tool</a> (<code>cirrusux repos clone {repo.name}</code>), or open the panel at its Tailscale or proxy address and copy the command there.</span></p>
{/if}
