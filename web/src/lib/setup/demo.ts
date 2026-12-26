// Setup on sample data: a server fresh from `cirrusux-setup init`.
import type { SetupRun, SetupView } from './types';

const DAY = 86400_000;

export function demoSetup(server: string): SetupView {
  const window = new Date(Date.now() + 6 * DAY).toISOString();
  const none = { sleeps: false, sleep: 0, backups: false, keep: 0, scans: false, apps: false, pages: [] };
  return {
    open: false, state: 'done', reopen: 'sudo cirrusux-setup panel-setup',
    server: {
      managed: true, role: 'server', tz: 'Europe/London', window, sleeps: true, sleep: 30, backups: true, backup: { every: 'day', times: ['03:30'] }, keep: 7,
      keyEnd: 'h7k2qx', scans: true, scan: 'weekly', apps: true, mediaRoots: ['/srv/media'], firewall: true, tailscale: false, pages: [],
    },
    gateway: { ...none, managed: true, role: 'gateway', tz: 'Europe/London', window, firewall: true, tailscale: true },
    pages: { on: [], can: ['git', 'builds', 'terminal', 'accounts', 'files', 'network'], closed: [] },
    panel: { name: server, updateCheck: true, assistant: 'off', assistantReady: true, assistantName: 'Assistant' },
    tailscale: { on: true, can: true },
  };
}

/** Plays a run through, a step at a time. */
export function playRun(steps: SetupRun['steps'], show: (r: SetupRun) => void): void {
  const run: SetupRun = { who: 'you', started: new Date().toISOString(), steps: steps.map((s) => ({ ...s, state: 'waiting' })) };
  let i = 0;
  const tick = () => {
    if (i > 0) run.steps[i - 1].state = 'done';
    if (i < run.steps.length) run.steps[i].state = 'running';
    else run.finished = new Date().toISOString();
    show(structuredClone(run));
    if (i++ < run.steps.length) setTimeout(tick, run.steps[i - 1].kind === 'app' ? 2600 : 1100);
  };
  tick();
}
