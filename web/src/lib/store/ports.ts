// What an app's port field says before anything is sent: the range, and
// who has a port already. The server checks again when it installs.

export interface TakenPort { port: number; by: string }

/** The ports in use that the panel knows of, without the app's own: other
 *  installed apps', other containers', and the panel's own when it is on
 *  the same machine. */
export function takenPorts(
  app: string,
  installed: { id: string; name: string; mainPort: number; options?: { ports?: Record<string, number>; tailnet?: number } }[],
  containers: { name: string; app: string; port: number | null }[],
  panel?: number,
): TakenPort[] {
  const out: TakenPort[] = [];
  for (const a of installed) {
    if (a.id === app) continue;
    for (const port of [a.mainPort, ...Object.values(a.options?.ports ?? {}), a.options?.tailnet]) if (port) out.push({ port, by: a.name });
  }
  const mine = (name: string) => name === app || name.startsWith(`${app}.`);
  for (const c of containers) if (c.port && !mine(c.name) && !out.some((t) => t.port === c.port)) out.push({ port: c.port, by: c.app });
  if (panel) out.push({ port: panel, by: 'CirrusUX' });
  return out;
}

/** Why a port can't be used, as the hint under its field; '' when it can. */
export function portProblem(port: unknown, taken: TakenPort[]): string {
  if (typeof port !== 'number' || !Number.isInteger(port) || port < 1024 || port > 65535) return 'Use a number from 1024 to 65535.';
  const t = taken.find((x) => x.port === port);
  return t ? `${t.by} already uses ${port}. Choose another.` : '';
}
