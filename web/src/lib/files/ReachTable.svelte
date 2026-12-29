<script lang="ts">
  // Which of the server's own accounts gets to which drive, by the server's
  // file permissions.
  import Badge from '../components/Badge.svelte';
  import Card from '../components/Card.svelte';
  import { can } from '../api.svelte';
  import { people, sshAllowed, type AccessInfo } from '../access';
  import { Eye, KeyRound, Lock, Shield } from '../icons';
  import { toSub, type Drive } from './files';
  let { drives, access }: { drives: Drive[]; access: AccessInfo | null } = $props();
  const ftp = $derived(access?.ftps?.userSet ? access.ftps.user : undefined);
  const names = $derived([...new Set([...people(access).map((u) => u.name), ...(ftp ? [ftp] : []), ...drives.flatMap((d) => Object.keys(d.reach ?? {}))])].slice(0, 8));
  const user = (n: string) => access?.users.find((u) => u.name === n);
  // A locked account gets nowhere, whatever the files say.
  const reach = (d: Drive, n: string) => (user(n)?.locked ? undefined : d.reach?.[n]);
</script>

<Card title="Folder access" subtitle={can('files', 'all') ? 'Server accounts, over SFTP and FTPS.' : undefined} info="Worked out from the server's own file permissions. To let an account add files to /srv/media, name it in APPS_MEDIA_USERS in host.env, then run: sudo cirrusux-setup apply apps">
  <div class="c-scroll"><table class="c-table">
    <thead><tr><th scope="col">Folder</th>{#each names as n}<th scope="col" class="mono">{n}</th>{/each}</tr></thead>
    <tbody>{#each drives as d (d.path)}
      <tr>
        <th scope="row"><span class="c-item"><a class="mono" href="#/file-manager/{toSub(d.path)}">{d.path}</a><span>{d.label}</span></span></th>
        {#each names as n}{@const r = reach(d, n)}<td>{#if r === 'change'}<Badge tone="accent">Read and write</Badge>{:else if r === 'read'}<Badge>{#snippet icon()}<Eye size={12} />{/snippet}Read only</Badge>{:else}<span class="faint">No access</span>{/if}</td>{/each}
      </tr>
    {/each}</tbody>
  </table></div>
  <div class="c-grid" style:--min="220px">
    {#each names as n}{@const u = user(n)}
      {#if u?.locked}<p class="c-note"><Lock /><span><code>{n}</code> is locked.</span></p>
      {:else if n === ftp}<p class="c-note"><Shield /><span><code>{n}</code> is for FTPS{#if access?.ftps?.home}{' '}and is shut inside <code>{access.ftps.home}</code>{/if}.</span></p>
      {:else if u && access && sshAllowed(access.ssh, u)}<p class="c-note"><KeyRound /><span><code>{n}</code> {u.keys.length ? `logs in over SFTP with ${u.keys.length === 1 ? 'a key' : `${u.keys.length} keys`}` : 'has no key yet'}.</span></p>{/if}
    {/each}
  </div>
</Card>

<style>
  a { color: var(--text); text-decoration: none; }
  a:hover { text-decoration: underline; }
  th span span { font-weight: 400; }
</style>
