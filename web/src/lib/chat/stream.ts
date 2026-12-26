// Reading an answer the gateway sends piece by piece (server-sent events).
// No imports beyond types, so the unit tests run it.

export interface StreamEvent { event: string; data: unknown }

/** Takes the complete events off the front of what has arrived so far. */
export function takeEvents(buf: string): { events: StreamEvent[]; rest: string } {
  const events: StreamEvent[] = [];
  const parts = buf.replace(/\r\n/g, '\n').split('\n\n');
  const rest = parts.pop() ?? '';
  for (const part of parts) {
    let event = 'message';
    const data: string[] = [];
    for (const line of part.split('\n')) {
      if (line.startsWith('event:')) event = line.slice(6).trim();
      else if (line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''));
    }
    if (!data.length) continue;
    try {
      events.push({ event, data: JSON.parse(data.join('\n')) });
    } catch {
      // A piece that isn't JSON says nothing the page can use.
    }
  }
  return { events, rest };
}

/** Calls on with each event of a response until it ends. */
export async function readEvents(res: { body: ReadableStream<Uint8Array> | null }, on: (e: StreamEvent) => void): Promise<void> {
  if (!res.body) return;
  const reader = res.body.getReader();
  const text = new TextDecoder();
  let buf = '';
  for (;;) {
    const { done, value } = await reader.read();
    buf += text.decode(value ?? new Uint8Array(), { stream: !done });
    const taken = takeEvents(done ? buf + '\n\n' : buf);
    buf = taken.rest;
    taken.events.forEach(on);
    if (done) return;
  }
}

/** A size in bytes as a person reads it: 2.5 GB. */
export function fmtBytes(n: number): string {
  if (n >= 1e9) return `${(n / 1e9).toFixed(n >= 1e10 ? 0 : 1)} GB`;
  if (n >= 1e6) return `${Math.round(n / 1e6)} MB`;
  return `${Math.max(1, Math.round(n / 1e3))} kB`;
}

/** How long and how much an answer took: "4.2 s · 310 tokens". */
export function fmtCost(ms?: number, tokens?: number): string {
  const out: string[] = [];
  if (ms) out.push(ms < 10_000 ? `${(ms / 1000).toFixed(1)} s` : `${Math.round(ms / 1000)} s`);
  if (tokens) out.push(`${tokens.toLocaleString('en-GB')} tokens`);
  return out.join(' · ');
}
