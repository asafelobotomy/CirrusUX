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

const VIA: Record<ModelReport['via'], string> = { chat: 'chat', ask: 'Ask panel', app: 'connected app' };

/** One report as one log line. */
export function reportLine(r: ModelReport): string {
  const who = `${r.from}, ${VIA[r.via] ?? r.via}`;
  const again = r.times > 1 ? ` [reported ${r.times} times, last ${r.last.slice(0, 19)}Z]` : '';
  return `${r.at.slice(0, 19)}Z [WRN] ${who}: ${r.about ? `${r.about}: ` : ''}${r.summary}${r.details ? ` | ${r.details}` : ''}${again}`;
}
