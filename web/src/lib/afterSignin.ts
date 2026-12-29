// The page someone asked for before they were sent to sign in, so they land
// on it afterwards. Kept in this tab only, and not for long.

const KEY = 'cirrus.after';
const KEPT_FOR = 30 * 60_000;

type Store = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

/** Remembers the address's page. Home and the setup wizard need no remembering. */
export function keepPage(hash: string, store: Store, now = Date.now()): void {
  if (!/^#\/[a-z]/.test(hash) || /^#\/(home|setup)(\/|$)/.test(hash)) return;
  try {
    store.setItem(KEY, JSON.stringify({ hash, at: now }));
  } catch {
    /* a browser that keeps nothing: they land on Home */
  }
}

/** The remembered page, once: '' when there is none or it is old. */
export function takePage(store: Store, now = Date.now()): string {
  try {
    const kept = JSON.parse(store.getItem(KEY) ?? 'null') as { hash?: unknown; at?: unknown } | null;
    store.removeItem(KEY);
    if (!kept || typeof kept.hash !== 'string' || typeof kept.at !== 'number') return '';
    return /^#\/[a-z]/.test(kept.hash) && now - kept.at >= 0 && now - kept.at < KEPT_FOR ? kept.hash : '';
  } catch {
    return '';
  }
}
