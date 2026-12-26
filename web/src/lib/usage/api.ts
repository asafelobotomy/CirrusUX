import { api, mode } from '../api.svelte';
import { now } from '../time.svelte';
import type { Sample } from './series';

/** A made-up week for the demo: busy evenings, asleep at night. */
function demo(): Sample[] {
  const end = Math.floor(now().getTime() / 1000);
  const out: Sample[] = [];
  for (let t = end - 7 * 86400; t <= end; t += 300) {
    const hour = ((t % 86400) / 3600 + 24) % 24;
    if (hour > 0.5 && hour < 7 && !(hour > 3.4 && hour < 4)) continue;
    const wave = Math.abs(Math.sin(t / 5000)) * Math.abs(Math.sin(t / 1700));
    const film = hour > 19 && hour < 22 ? 1 : 0;
    out.push({ t, c: 4 + wave * 14 + film * 22, m: 5.2e9 + wave * 1.4e9 + film * 9e8, i: 2e4 + wave * 4e5, o: 3e4 + wave * 2e5 + film * 2.6e6, h: 38 + wave * 7 + film * 9 });
  }
  return out;
}

export const getUsage = (): Promise<Sample[]> =>
  mode.live ? api<{ samples: Sample[] | null }>('/api/usage').then((r) => r.samples ?? []) : Promise.resolve(demo());
