// The first-launch setup's state: what the gateway says, the answers so far,
// and applying them. Answers are kept on the gateway as they're given, so
// setup can go on from another device; nothing changes until apply().
import { api, ApiError, mode } from '../api.svelte';
import { appKey, cleanOptions, defaultOptions, type CatalogueApp } from '../catalogue';
import { settings } from '../state/settings.svelte';
import { store } from '../state/store.svelte';
import { go, toast, ui } from '../state/ui.svelte';
import { now } from '../time.svelte';
import { demoSetup, playRun } from './demo';
import { noPeople, peopleChanged, readPeople, withoutPasswords, type PeopleDraft } from './people';
import { current, fromDraft, hostChanges, listed, nameError, nextRun, pageLines, panelChanges, scheduleError, scheduleText, serverLines, toDraft, wallClock, type Line } from './plan';
import { STEPS, type Answers, type Schedule, type SetupRun, type SetupStep, type SetupView, type Signin, type StepId } from './types';

export const wizard = $state({
  view: null as SetupView | null,
  a: {} as Answers,
  people: noPeople() as PeopleDraft,
  /** Pressed Apply; the gateway has answered or is about to. */
  applying: false,
  error: '',
  /** The gateway isn't answering just now: it restarts when its pages change. */
  away: false,
});

export const inSetup = (): boolean => ui.route === 'setup' && !!wizard.view;

/** The step in the address; past the end of a run, the last screen. */
export function stepNow(): StepId | 'done' {
  const run = wizard.view?.run;
  if (run && (!run.finished || ui.sub === 'done')) return 'done';
  const id = ui.sub.split('/')[0];
  return STEPS.some((s) => s.id === id) ? (id as StepId) : 'welcome';
}

export const goStep = (id: StepId): void => go('setup', id);
export const stepAfter = (id: StepId, by = 1): StepId => STEPS[Math.min(STEPS.length - 1, Math.max(0, STEPS.findIndex((s) => s.id === id) + by))].id;

function start(v: SetupView): void {
  wizard.view = v;
  wizard.a = fromDraft(v.draft, v);
  wizard.people = readPeople((v.draft as { people?: unknown } | undefined)?.people);
  saved = JSON.stringify(draft());
}

/** Asks the gateway once, when the panel opens. On a machine that has just
 *  been set up in the terminal, the wizard opens by itself. */
export async function loadSetup(): Promise<void> {
  if (!mode.live) return start(demoSetup(mode.server));
  try {
    start(await api<SetupView>('/api/setup'));
  } catch (e) {
    // Only owners set a server up; an older gateway has no such page.
    if (!(e instanceof ApiError) || ![403, 404].includes(e.status)) console.warn('Could not read the setup', e);
    return;
  }
  if (!wizard.view?.open) return;
  if (ui.route !== 'setup') {
    ui.route = 'setup';
    ui.sub = '';
    go('setup');
  }
  if (wizard.view.run && !wizard.view.run.finished) follow();
}

/** Takes over what changed on the gateway, and keeps the answers. */
export async function refreshSetup(): Promise<void> {
  if (!mode.live || !wizard.view) return;
  try {
    const kept = toDraft($state.snapshot(wizard.a), wizard.view);
    const v = await api<SetupView>('/api/setup');
    wizard.view = v;
    wizard.a = fromDraft(kept, v);
    wizard.away = false;
  } catch {
    wizard.away = true;
  }
}

/** "Run setup again" and "Finish setting up": from the start, with any kept answers. */
export async function openSetup(): Promise<void> {
  wizard.error = '';
  await refreshSetup();
  go('setup');
}

// ---- the draft ----

let saved = '';
let saveTimer: ReturnType<typeof setTimeout> | undefined;

function draft(): Record<string, unknown> {
  if (!wizard.view) return {};
  const d: Record<string, unknown> = toDraft($state.snapshot(wizard.a), $state.snapshot(wizard.view) as SetupView);
  const people = $state.snapshot(wizard.people) as PeopleDraft;
  if (peopleChanged(people)) d.people = withoutPasswords(people);
  return d;
}

async function saveDraft(): Promise<boolean> {
  clearTimeout(saveTimer);
  const json = JSON.stringify(draft());
  if (!mode.live || json === saved) return true;
  try {
    await api('/api/setup/draft', { method: 'PUT', body: json });
    saved = json;
    return true;
  } catch {
    return false;
  }
}

/** Keeps the answers a moment after the last change. Called from an effect. */
export function keepDraft(): void {
  const json = JSON.stringify(draft());
  clearTimeout(saveTimer);
  if (json !== saved && !wizard.applying && stepNow() !== 'done') saveTimer = setTimeout(() => void saveDraft(), 700);
}

/** "Leave and finish later". */
export async function leaveSetup(): Promise<void> {
  if (!(await saveDraft())) toast("Your answers couldn't be kept: the gateway isn't answering.", 'warn');
  if (mode.live) {
    try {
      await api('/api/setup/leave', { method: 'POST' });
      if (wizard.view) Object.assign(wizard.view, { open: false, state: wizard.view.state === 'done' ? 'done' : 'left' });
    } catch (e) {
      toast((e as Error).message, 'warn');
    }
  } else if (wizard.view) wizard.view.state = 'left';
  go('home');
}

// ---- the review and the plan ----

export const twelve = (): boolean => settings.clock === '12';
export const when = (s: Schedule): string => scheduleText(s, twelve());
export const nextBackup = (s: Schedule): string => nextRun(s, wallClock(mode.live ? new Date() : now(), wizard.view?.server?.tz || mode.tz), twelve());

/** The apps chosen that can still be installed. */
export const chosenApps = (): CatalogueApp[] =>
  wizard.a.apps.map((k) => store.catalogue.find((x) => appKey(x) === k)).filter((x): x is CatalogueApp => !!x && !store.installed.some((i) => i.id === x.id));

function peopleLines(d: PeopleDraft): Line[] {
  const out: Line[] = [];
  if (d.add.length) out.push({ text: `Make ${d.add.length === 1 ? 'an account' : 'accounts'} for ${listed(d.add.map((p) => `${p.name || p.id}, ${p.role === 'admin' || p.role === 'owner' ? 'an' : 'a'} ${(p.role ?? 'member').replace(/^./, (c) => c.toUpperCase())}`))}`, change: true });
  const edits = Object.keys(d.edit);
  if (edits.length) out.push({ text: `Change what ${listed(edits)} may do`, change: true });
  if (d.rules) out.push({ text: 'Change the sign-in rules', change: true });
  if (d.starts) out.push({ text: 'Change what the roles start with', change: true });
  if (!out.length) out.push({ text: 'Nobody is added, and the sign-in rules stay as they are', change: false });
  return out;
}

export interface Group { step: StepId; title: string; lines: Line[] }

export function review(): Group[] {
  const v = wizard.view!, a = wizard.a, panel = panelChanges(a, v);
  const assistant = { off: 'Assistant off', summaries: 'Assistant on, with summaries only', logs: 'Assistant on, and it may read log lines you select' }[a.assistant];
  return [
    { step: 'preferences', title: 'Preferences', lines: [{ text: 'Your theme, text size and clock are saved already', change: false }, { text: assistant, change: 'assistant' in panel }] },
    { step: 'people', title: 'People', lines: peopleLines(wizard.people) },
    { step: 'server', title: 'Server', lines: serverLines(a, v, when) },
    { step: 'pages', title: 'Pages and apps', lines: pageLines(a, v, chosenApps()) },
  ];
}

/** What must be put right first, and where. */
export function problem(): { step: StepId; text: string } | null {
  if (nameError(wizard.a.name)) return { step: 'server', text: `The server's name: ${nameError(wizard.a.name)}` };
  const bad = wizard.a.backup && scheduleError(wizard.a.backup);
  return bad ? { step: 'server', text: `Backups: ${bad}` } : null;
}

// ---- applying ----

export async function applySetup(): Promise<void> {
  const v = $state.snapshot(wizard.view) as SetupView, a = $state.snapshot(wizard.a) as Answers;
  const apps = chosenApps();
  wizard.applying = true;
  wizard.error = '';
  clearTimeout(saveTimer);
  if (!mode.live) {
    const steps: SetupStep[] = review().flatMap((g) => g.lines.filter((l) => l.change).map((l) => ({ kind: l.text.startsWith('Install ') ? 'app' : 'server', label: l.text, state: 'waiting' }) as SetupStep));
    playRun(steps, (r) => (wizard.view!.run = r));
    begun();
    return;
  }
  try {
    const people = $state.snapshot(wizard.people) as PeopleDraft;
    const run = await api<SetupRun>('/api/setup/apply', {
      method: 'POST',
      body: JSON.stringify({
        panel: panelChanges(a, v), host: hostChanges(a, v), people,
        apps: apps.map((x) => ({ app: x.id, store: x.source || 'built-in', name: x.name, options: JSON.stringify(cleanOptions(x, defaultOptions(x, v.server?.mediaRoots?.[0]))) })),
      }),
    });
    wizard.view!.run = run;
    begun();
    follow();
  } catch (e) {
    wizard.error = (e as Error).message;
  }
  wizard.applying = false;
}

/** The answers are the gateway's now: a later setup starts afresh. */
function begun(): void {
  wizard.a = current($state.snapshot(wizard.view) as SetupView);
  wizard.people = noPeople();
  wizard.applying = false;
  saved = JSON.stringify(draft());
  go('setup', 'done');
}

export async function retrySetup(): Promise<void> {
  try {
    wizard.view!.run = await api<SetupRun>('/api/setup/retry', { method: 'POST' });
    follow();
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

let following: ReturnType<typeof setTimeout> | undefined;

/** Follows a run to its end, through the gateway's own restart. */
function follow(): void {
  clearTimeout(following);
  following = setTimeout(async () => {
    await refreshSetup();
    if (wizard.away || !wizard.view?.run?.finished) follow();
  }, 1500);
}

/** Out of setup. The panel starts again, as its pages may have changed. */
export function openPanel(route: 'home' | 'git' | 'backups' = 'home'): void {
  go(route);
  if (mode.live) location.reload();
}

// ---- Tailscale ----

const inProgress = (t: Signin): boolean => t.state === 'starting' || t.state === 'waiting';
let asking: ReturnType<typeof setTimeout> | undefined;

/** Has the server ask Tailscale for a sign-in link. */
export async function startSignin(): Promise<void> {
  try {
    wizard.view!.tailscale = await api<Signin>('/api/setup/tailscale', { method: 'POST' });
    followSignin();
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

/** Watches a sign-in until it ends. Returns what stops the watching. */
export function followSignin(): () => void {
  const stop = () => clearTimeout(asking);
  stop();
  if (mode.live && wizard.view && inProgress(wizard.view.tailscale))
    asking = setTimeout(async () => {
      try {
        wizard.view!.tailscale = await api<Signin>('/api/setup/tailscale');
      } catch {
        /* asked again in a moment */
      }
      followSignin();
    }, 2500);
  return stop;
}
