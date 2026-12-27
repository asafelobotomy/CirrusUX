// Reads a session's output from the gateway until the session ends, and
// carries on from the same place when the connection is lost.

/** ended: the session is over. elsewhere: another window shows it now.
 *  stopped: this page let go of it. refused: the gateway said no. */
export type End = { why: 'ended' | 'elsewhere' | 'stopped' } | { why: 'refused'; message: string };

export interface StreamDeps {
  get: (from: number, take: boolean, signal: AbortSignal) => Promise<Response>;
  /** Shows output; old is what came out before this page was reading. */
  data: (bytes: Uint8Array, old: boolean) => Promise<void>;
  /** Some output is gone for good: start from a clean screen. */
  gap: () => void;
  state: (s: 'open' | 'lost') => void;
  wait?: (ms: number, signal: AbortSignal) => Promise<void>;
}

const sleep = (ms: number, signal: AbortSignal) => new Promise<void>((done) => {
  if (signal.aborted) return done();
  const t = setTimeout(done, ms);
  signal.addEventListener('abort', () => { clearTimeout(t); done(); }, { once: true });
});

export class Stream {
  /** The place reading has got to, in bytes since the session began. */
  at = 0;
  #stopped = false;
  #ctl = new AbortController();
  #d: StreamDeps;
  constructor(d: StreamDeps) {
    this.#d = d;
  }

  /** Lets go of the session, which goes on without a page. */
  stop(): void {
    this.#stopped = true;
    this.#ctl.abort();
  }

  /** Connects again now: the network changed, or typing got no answer. */
  retry(): void {
    this.#ctl.abort();
  }

  /** fresh: a session this page just opened, whose first output is new. */
  async run({ take = false, fresh = false } = {}): Promise<End> {
    const wait = this.#d.wait ?? sleep;
    let fails = 0;
    let busy = 0;
    this.#stopped = false;
    while (!this.#stopped) {
      this.#ctl = new AbortController();
      const signal = this.#ctl.signal;
      try {
        const res = await this.#d.get(this.at, take, signal);
        if (res.status === 404) return { why: 'ended' };
        if (res.status === 409) {
          // The gateway may not have noticed yet that a page went away.
          if (busy++) return { why: 'elsewhere' };
          await wait(700, signal);
          continue;
        }
        if (res.status >= 400 && res.status < 500) return { why: 'refused', message: (await res.text()).trim() };
        if (!res.ok || !res.body) throw new Error(res.statusText);
        take = false;
        busy = 0;
        const from = Number(res.headers.get('X-Cirrus-From') ?? this.at);
        const end = fresh ? 0 : Number(res.headers.get('X-Cirrus-End') ?? 0);
        fresh = false;
        if (from !== this.at) this.#d.gap();
        this.at = from;
        this.#d.state('open');
        const reader = res.body.getReader();
        for (;;) {
          const { done, value } = await reader.read();
          if (done) break;
          fails = 0;
          const old = Math.max(0, Math.min(value.length, end - this.at));
          this.at += value.length;
          if (old) await this.#d.data(value.subarray(0, old), true);
          if (old < value.length) await this.#d.data(value.subarray(old), false);
        }
      } catch {
        if (this.#stopped) break;
        this.#d.state('lost');
        // Cut by something else than retry(): never ask again at once. A page
        // being closed (Firefox) would take the session from the one after it.
        if (!this.#ctl.signal.aborted) fails ||= 1;
      }
      // Asking again is what tells an ended session from a cut connection.
      if (fails) await wait(Math.min(10_000, 250 * 2 ** fails), this.#ctl.signal);
      fails++;
    }
    return { why: 'stopped' };
  }
}
