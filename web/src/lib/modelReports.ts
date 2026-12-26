// Bugs that language models reported (docs/CHAT.md), as lines for the Logs
// page. The gateway keeps them, so they can be read while the server sleeps.

export interface ModelReport {
  at: string;
  /** How the model reached the server. */
  via: 'chat' | 'ask' | 'app';
  /** The model and its connection, or the connected app. */
  from: string;
  summary: string;
  about?: string;
  details?: string;
  times: number;
  last: string;
}

/** One question the panel asked a model. */
export interface ModelUse { at: string; via: string; model: string; conn: string; local: boolean; tokensIn: number; tokensOut: number; ms: number; tools?: string[]; error?: string }

const USE: Record<string, string> = { chat: 'chat', ask: 'Ask panel', digest: 'morning digest', test: 'connection test' };

export function useLine(u: ModelUse): string {
  const tokens = u.tokensIn + u.tokensOut ? `${u.tokensIn} tokens in, ${u.tokensOut} out` : 'tokens not given';
  const parts = [`${u.model} (${u.conn}${u.local ? ', your own hardware' : ', hosted'})`, USE[u.via] ?? u.via, tokens, `${(u.ms / 1000).toFixed(1)} s`];
  if (u.tools?.length) parts.push(`looked at ${[...new Set(u.tools)].join(', ')}`);
  if (u.error) parts.push(u.error === 'stopped' ? 'stopped' : `failed: ${u.error}`);
  return `${u.at.slice(0, 19)}Z [${u.error && u.error !== 'stopped' ? 'WRN' : 'INF'}] ${parts.join(' · ')}`;
}

const VIA: Record<ModelReport['via'], string> = { chat: 'chat', ask: 'Ask panel', app: 'connected app' };

/** One report as one log line. */
export function reportLine(r: ModelReport): string {
  const who = `${r.from}, ${VIA[r.via] ?? r.via}`;
  const again = r.times > 1 ? ` [reported ${r.times} times, last ${r.last.slice(0, 19)}Z]` : '';
  return `${r.at.slice(0, 19)}Z [WRN] ${who}: ${r.about ? `${r.about}: ` : ''}${r.summary}${r.details ? ` | ${r.details}` : ''}${again}`;
}
