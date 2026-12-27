// Writing an app of the owner's own: the form's fields and the definition
// they make (catalogue.App). The server checks it all again.
import type { CatalogueApp } from '../catalogue.ts';

export interface OwnFolder {
  path: string;
  /** own: a folder of the app's own; media: one of the owner's. */
  kind: 'own' | 'media';
  writable: boolean;
  /** The name it has already, which its files are kept under. */
  name?: string;
}

export interface OwnForm {
  name: string;
  image: string;
  tag: string;
  port: number | null;
  https: boolean;
  folders: OwnFolder[];
  env: { name: string; value: string }[];
  runAsUser: boolean;
}

/** The first CirrusUX that makes passwords for apps and runs several containers. */
const SINCE = '0.16.0';

export const emptyForm = (): OwnForm => ({ name: '', image: '', tag: '', port: null, https: false, folders: [], env: [], runAsUser: false });

/** "My App 2" as an id: my-app-2. */
export const slug = (name: string): string => name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+|-+$/g, '').slice(0, 31).replace(/-+$/, '');

/** "ghcr.io/me/app:1.2" as its image and version. */
export function splitImage(s: string): { image: string; tag: string } {
  const plain = s.trim().replace(/@sha256:.*$/, '');
  const m = /^(.*):([^/:]+)$/.exec(plain);
  return m ? { image: m[1], tag: m[2] } : { image: plain, tag: '' };
}

function folderName(path: string, taken: Set<string>): string {
  const base = (path.split('/').filter(Boolean).pop() ?? '').toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^[^a-z]+/, '').slice(0, 24) || 'data';
  let name = base;
  for (let i = 2; taken.has(name); i++) name = `${base}-${i}`;
  taken.add(name);
  return name;
}

/** The definition the form describes, pinned to digest. base is the one it
 *  was opened from: what the form doesn't show stays. */
export function definitionFrom(f: OwnForm, image: string, digest: string, base?: CatalogueApp): CatalogueApp {
  const taken = new Set(f.folders.map((x) => x.name).filter((n): n is string => !!n));
  const env = f.env.filter((e) => e.name.trim()).map((e) => ({ name: e.name.trim(), value: e.value }));
  const old = base?.ports[0];
  const port = f.port ?? 80;
  const app: CatalogueApp = {
    icon: 'Package', color: '#5b8def', group: 'Your own', website: '', description: `${f.image.trim()}, set up by you.`,
    ...(base ? definitionOf(base) : {}),
    id: base?.id ?? slug(f.name), name: f.name.trim(), image, tag: f.tag.trim(), digest,
    ports: [{ name: old?.name ?? 'web', container: port, host: old?.host ?? (port >= 1024 ? port : 8000 + port), main: true, ...(f.https ? { https: true } : {}) }],
    volumes: f.folders.filter((x) => x.path.trim()).map((x) => {
      const path = x.path.trim();
      const name = x.name ?? folderName(path, taken);
      return x.kind === 'media' ? { name, path, kind: 'media' as const, writable: x.writable, label: `Folder for ${path}` } : { name, path, kind: 'data' as const };
    }),
    env,
    runAsUser: f.runAsUser,
  };
  if (env.some((e) => e.value.includes('{{secret:')) && (app.minVersion ?? '').localeCompare(SINCE, undefined, { numeric: true }) < 0) app.minVersion = SINCE;
  return app;
}

/** The form for a definition, or null if it holds more than the form shows. */
export function formFrom(a: CatalogueApp): OwnForm | null {
  if (a.services?.length || a.devices?.length || a.ports.length !== 1 || (a.ports[0].protocol ?? 'tcp') !== 'tcp' || a.check || a.env?.some((e) => e.choices) || a.volumes.some((v) => v.kind === 'config' || v.kind === 'cache')) return null;
  return {
    name: a.name, image: a.image, tag: a.tag, port: a.ports[0].container, https: !!a.ports[0].https, runAsUser: !!a.runAsUser,
    folders: a.volumes.map((v) => ({ path: v.path, kind: v.kind === 'media' ? 'media' : 'own', writable: !!v.writable, name: v.name })),
    env: (a.env ?? []).map((e) => ({ name: e.name, value: e.value ?? '' })),
  };
}

/** Only what a definition may hold: the gateway's own fields are left out. */
export function definitionOf(a: CatalogueApp): CatalogueApp {
  const { source: _s, serial: _n, unavailable: _u, needsVersion: _v, ...def } = a;
  return def as CatalogueApp;
}

/** A pasted definition, read far enough to show it; or why it can't be. */
export function readDefinition(text: string): { app?: CatalogueApp; error?: string } {
  let v: unknown;
  try {
    v = JSON.parse(text);
  } catch (e) {
    return { error: `This isn't JSON: ${(e as Error).message}` };
  }
  const a = v as CatalogueApp;
  if (!a || typeof a !== 'object' || Array.isArray(a)) return { error: 'This holds no app.' };
  for (const k of ['id', 'name', 'image', 'tag', 'digest'] as const) if (typeof a[k] !== 'string' || !a[k]) return { error: `Its ${k} is missing.` };
  if (!Array.isArray(a.ports) || !a.ports.length) return { error: 'It needs at least one port.' };
  return { app: { ...a, volumes: a.volumes ?? [], env: a.env ?? [], devices: a.devices ?? [], services: a.services ?? [] } };
}
