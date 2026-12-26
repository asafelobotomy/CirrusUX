<script lang="ts">
  // The mark in front of a level: how much it lets someone do.
  import type { Tone } from './people';
  import { Check, Eye, Minus, X } from '../icons';
  let { tone, size = 14 }: { tone: Tone; size?: number } = $props();
  const Icon = $derived({ all: Check, part: Minus, look: Eye, none: X }[tone]);
</script>

<span class={tone} aria-hidden="true"><Icon {size} /></span>

<style>
  span { display: inline-flex; flex: none; }
  .all { color: var(--ok); }
  .part { color: var(--warn); }
  .look { color: var(--accent); }
  .none { color: var(--text-faint); }
</style>
