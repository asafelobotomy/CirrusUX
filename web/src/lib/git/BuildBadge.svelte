<script lang="ts">
  // A build's state as a pill. Waiting for a sleeping server is violet, not a warning.
  import Badge from '../components/Badge.svelte';
  import { CircleCheck, CircleX, Loader, Moon, Square } from '../icons';
  import { stateText, type BuildState } from './builds';
  import { power } from '../state/power.svelte';
  import { mode } from '../api.svelte';
  let { state }: { state: BuildState } = $props();
  const asleep = $derived(state === 'queued' && power.state !== 'awake');
  const tone = $derived(({ passed: 'ok', failed: 'bad', running: 'info', queued: 'sleep', cancelled: 'neutral' } as const)[state]);
  const Icon = $derived({ passed: CircleCheck, failed: CircleX, running: Loader, queued: Moon, cancelled: Square }[state]);
</script>

<Badge {tone}>{#snippet icon()}<Icon size={13} />{/snippet}{asleep ? `Waiting for ${mode.server}` : state === 'queued' ? 'Waiting' : stateText(state)}</Badge>
