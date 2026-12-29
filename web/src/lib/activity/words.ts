// How a change reads in Activity: its icon, who did it, and whether it was
// a person. Worked out from the log's own words, which stay as written.
import type { Component } from 'svelte';
import * as I from '../icons';
import { mode } from '../api.svelte';
import type { live } from '../state/live.svelte';
import { viaOther } from './days';

type Entry = (typeof live.changelog)[number];
export interface Look { icon: Component; tone: 'accent' | 'ok' | 'warn' | 'bad' | 'sleep' | 'info' | 'neutral' }

const LOOKS: [RegExp, Component, Look['tone']][] = [
  [/fail|\((no answer|interrupted)\)$/i, I.TriangleAlert, 'bad'],
  [/\b(woke|wake|awake)\b/i, I.Sun, 'ok'],
  [/\bsleep/i, I.Moon, 'sleep'],
  [/\bbackup/i, I.Archive, 'accent'],
  [/\b(build|pipeline)/i, I.Hammer, 'accent'],
  [/\b(repositor|push|branch|tag|commit|git)/i, I.GitBranch, 'accent'],
  [/\b(sftp|terminal)\b/i, I.SquareTerminal, 'info'],
  [/^refused\b/i, I.Lock, 'warn'],
  [/\b(ssh key|account|token|password|signed)/i, I.KeyRound, 'warn'],
  [/\b(dns|tailscale|network)/i, I.Network, 'info'],
  [/\b(moved|renamed|deleted|folder|file|permission|archive)/i, I.Folder, 'warn'],
  [/\b(updat|upgrad|cirrusux)/i, I.RefreshCw, 'accent'],
  [/\b(install|remov|start|stopp|restart)/i, I.Package, 'accent'],
];

export function iconFor(what: string, result = ''): Look {
  if (/^(failed: |finished, .*infected)/.test(result)) return { icon: I.TriangleAlert, tone: 'bad' };
  const hit = LOOKS.find(([re]) => re.test(what));
  return hit ? { icon: hit[1], tone: hit[2] } : { icon: I.History, tone: 'neutral' };
}

/** Whether a person did it, rather than a timer or the gateway by itself. */
export const byPerson = (e: Entry): boolean => e.who.startsWith('you') || (mode.live && !!mode.user && (e.who === mode.user || e.who.startsWith(mode.user + ' '))) || e.who.includes('@');

/** Who did it. A change made with the command line tool or by a connected
 *  app says so itself, so it isn't "from the panel". */
export const whoName = (who: string, what = ''): string =>
  who === 'you' || (mode.live && !!mode.user && who === mode.user) ? (viaOther(what) ? 'you' : 'you, from the panel') : who.replace(/^system-backup$/, 'system backup');

export const undoable = (e: Entry): boolean => !!(mode.live ? e.undoAction : e.undo);
