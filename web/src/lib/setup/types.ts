// What the gateway says about setup (internal/gateway/setup.go) and what the
// wizard keeps until the last step.

export interface Schedule { every: 'day' | 'week' | 'month'; days?: string[]; day?: number; times: string[] }

/** How one machine is set up (hostsetup.Status). */
export interface HostSetup {
  managed: boolean;
  role?: 'single' | 'server' | 'gateway';
  tz?: string;
  /** Until when the panel may switch pages on here; absent when closed. */
  window?: string;
  sleeps: boolean;
  sleep: number;
  backups: boolean;
  /** Absent when the schedule is one only the terminal can write; backupText says it. */
  backup?: Schedule;
  backupText?: string;
  keep: number;
  keyEnd?: string;
  scans: boolean;
  scan?: string;
  apps: boolean;
  mediaRoots?: string[];
  firewall: boolean;
  tailscale: boolean;
  pages: string[];
}

export type AssistantLevel = 'off' | 'summaries' | 'logs';

export interface PanelSetup { name: string; updateCheck: boolean; assistant: AssistantLevel; assistantReady: boolean; assistantName: string }

export interface Signin { on: boolean; can: boolean; state?: '' | 'starting' | 'waiting' | 'done' | 'failed'; step?: string; link?: string; qr?: string; error?: string }

export interface SetupStep { kind: 'people' | 'panel' | 'server' | 'gateway' | 'app'; label: string; state: 'waiting' | 'running' | 'done' | 'failed'; detail?: string; error?: string }

export interface SetupRun { who: string; started: string; finished?: string; failed?: boolean; steps: SetupStep[] }

export interface SetupView {
  open: boolean;
  state: '' | 'pending' | 'left' | 'done';
  server: HostSetup | null;
  gateway?: HostSetup;
  pages: { on: string[]; can: string[]; closed: string[] };
  panel: PanelSetup;
  tailscale: Signin;
  /** What to type on a machine to switch pages on after setup. */
  reopen: string;
  draft?: Partial<Answers>;
  run?: SetupRun;
}

/** Everything the wizard asks that waits for the last step. */
export interface Answers {
  name: string;
  updateCheck: boolean;
  assistant: AssistantLevel;
  sleep: number;
  /** Null keeps a schedule written in the terminal. */
  backup: Schedule | null;
  keep: number;
  scan: string;
  pages: string[];
  /** Keys of chosen apps (catalogue.appKey). */
  apps: string[];
}

export type StepId = 'welcome' | 'preferences' | 'people' | 'server' | 'pages' | 'review';

export const STEPS: { id: StepId; label: string }[] = [
  { id: 'welcome', label: 'Welcome' },
  { id: 'preferences', label: 'Preferences' },
  { id: 'people', label: 'People' },
  { id: 'server', label: 'Server' },
  { id: 'pages', label: 'Pages and apps' },
  { id: 'review', label: 'Review' },
];
