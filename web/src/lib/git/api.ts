// The Git page's view of the gateway (/api/git/...). In demo mode every
// read answers from sample data.
import { api, mode } from '../api.svelte';
import * as demo from '../demo/git';
import * as demoBuilds from '../demo/builds';
import * as demoActivity from '../demo/gitActivity';
import type { BuildLog, BuildRun, BuildSettings, Pipeline, SecretInfo, Starter } from './builds';
import type { GitActivity } from './people';
import type { MirrorView } from './mirror';
import * as demoPulls from '../demo/pulls';
import type { Comparison, Pull, PullDetail } from './pulls';

export interface RepoSummary {
  name: string;
  description: string;
  defaultBranch: string;
  size: number;
  lastCommit: string | null;
  empty: boolean;
  /** What the last health check found; absent before the first one and from an older gateway. */
  health?: Health;
  /** git couldn't read it (it is damaged): only its name, size and health are known. */
  unreadable?: boolean;
}
export interface Health { checked: string; ok: boolean; problems?: string[]; tidied: boolean; seconds: number }
/** Something a push made that is neither a branch nor a tag. */
export interface OtherRef { name: string; commit: string }
export interface Branch { name: string; commit: string; subject: string; time: string }
/** annotated: made with a message, which says who made it. signed isn't checked here. */
export interface Tag { name: string; commit: string; time: string; annotated?: boolean; signed?: boolean; tagger?: string; subject?: string }
/** protect: which branches a push can't rewrite. Absent from an older gateway, which protects none. */
export interface Repo extends RepoSummary { branches: Branch[]; tags: Tag[]; cloneUrl: string; /** The clone address has the panel's own certificate, which git doesn't trust by itself. */ cloneOwnCert?: boolean; /** Whether this person may push and change its settings; absent in the demo. */ mayChange?: boolean; protect?: 'default' | 'all' | 'off'; protectTags?: 'versions' | 'all' | 'off'; others?: OtherRef[]; /** What a push may bring. */ rules?: { secrets: boolean; maxFileMB: number; blocked: string[] }; /** Words that become links in messages. */ links?: { prefix: string; url: string }[] }
export interface TreeEntry { name: string; type: 'file' | 'folder' | 'link' | 'submodule'; size: number; mode: string }
export interface Tree { commit: string; empty: boolean; entries: TreeEntry[] }
export interface Blob { path: string; size: number; binary: boolean; tooLarge: boolean; text: string }
export interface Commit { sha: string; parents: string[]; author: string; email: string; time: string; subject: string }
export interface FileDiff {
  path: string;
  oldPath?: string;
  change: 'added' | 'deleted' | 'modified' | 'renamed';
  added: number;
  removed: number;
  binary: boolean;
  patch: string;
}
/** verified: by a listed key. unknown: by a key that isn't listed. bad: doesn't hold. unchecked: a kind the server doesn't check. */
export interface Signature { state: 'verified' | 'unknown' | 'bad' | 'unchecked'; kind: 'ssh' | 'gpg'; key?: string }
export interface CommitDetail extends Commit { message: string; files: FileDiff[]; truncated: boolean; signature?: Signature }
export interface Trashed { id: string; name: string; deletedAt: string; size: number }
export interface GitToken { id: string; name: string; owner: string; scope: 'read' | 'read-write'; created: string; lastUsed?: string; repo?: string; expires?: string }

const repoPath = (name: string) => `/api/git/repos/${encodeURIComponent(name)}`;
const qs = (o: Record<string, string | number | undefined>) => {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(o)) if (v !== undefined && v !== '') p.set(k, String(v));
  const s = p.toString();
  return s ? '?' + s : '';
};

export const listRepos = (): Promise<RepoSummary[]> => (mode.live ? api('/api/git/repos') : demo.listRepos());
export const getRepo = (name: string): Promise<Repo> => (mode.live ? api(repoPath(name)) : demo.getRepo(name));
export const getTree = (name: string, ref = '', path = ''): Promise<Tree> =>
  mode.live ? api(repoPath(name) + '/tree' + qs({ ref, path })) : demo.getTree(name, path);
/** A folder's listing, or { file: true } when the path is a file's: no failed request to find out. */
export const getTreeOrFile = (name: string, ref = '', path = ''): Promise<Tree | { file: true }> =>
  mode.live ? api(repoPath(name) + '/tree' + qs({ ref, path, or: path ? 'file' : '' })) : demo.getTree(name, path);
export const getBlob = (name: string, ref = '', path = ''): Promise<Blob> =>
  mode.live ? api(repoPath(name) + '/blob' + qs({ ref, path })) : demo.getBlob(name, path);
export const getCommits = (name: string, ref = '', path = '', page = 1): Promise<Commit[]> =>
  mode.live ? api(repoPath(name) + '/commits' + qs({ ref, path, page })) : demo.getCommits(name, page);
export const getCommit = (name: string, sha: string): Promise<CommitDetail> =>
  mode.live ? api(repoPath(name) + '/commit/' + encodeURIComponent(sha)) : demo.getCommit(name, sha);
/** The newest commit that touched each entry of a folder. */
export const getLast = (name: string, ref = '', path = ''): Promise<Record<string, { sha: string; subject: string; time: string }>> =>
  mode.live ? api(repoPath(name) + '/last' + qs({ ref, path })) : demo.getLast(name, path);
/** Which commit last changed each line of a file: spans of lines, top to bottom. */
export interface Blame { path: string; spans: { sha: string; lines: number }[]; commits: Record<string, { author: string; time: string; subject: string }> }
export const getBlame = (name: string, ref = '', path = ''): Promise<Blame> => api(repoPath(name) + '/blame' + qs({ ref, path }));
/** line is 0 for a file whose name matched. */
export interface Match { path: string; line: number; text?: string }
export interface Found { repos: { repo: string; commit: string; /** The default branch, which was searched; absent from an older gateway. */ branch?: string; matches: Match[]; more?: boolean }[]; partial?: boolean }
export const searchCode = (q: string, repo = ''): Promise<Found> => api('/api/git/search' + qs({ q, repo }));
/** One repository GitHub listed; name is what it would be called here. */
export interface GitHubRepo { name: string; url: string; private?: boolean; fork?: boolean; archived?: boolean; description?: string; kb: number; here?: boolean; odd?: boolean }
export const listGitHub = (owner: string): Promise<{ repos: GitHubRepo[]; more: boolean; token: boolean }> => api('/api/git/github/repos' + qs({ owner }));
/** Commits new contents for one text file on a branch; was is the commit the branch was at when it was opened. */
export const putFile = (name: string, body: { branch: string; path: string; content: string; message: string; was: string }): Promise<{ commit: string }> =>
  api(repoPath(name) + '/file', { method: 'PUT', body: JSON.stringify(body) });
export const getActivity = (): Promise<GitActivity> => (mode.live ? api('/api/git/activity') : demoActivity.getActivity());
export const putMe = (me: { name: string; emails: string[] }): Promise<unknown> =>
  mode.live ? api('/api/git/me', { method: 'PUT', body: JSON.stringify(me) }) : demoActivity.putMe(me);
export const listTrash = (): Promise<Trashed[]> => (mode.live ? api('/api/git/trash') : demo.listTrash());
export const listTokens = (): Promise<GitToken[]> => (mode.live ? api('/api/git/tokens') : demo.listTokens());

/** repo: the one repository the token reaches ('' for all). days: how long it lasts (0 for no end). */
export function createToken(name: string, scope: GitToken['scope'], repo = '', days = 0): Promise<{ token: GitToken; secret: string }> {
  if (!mode.live) return demo.createToken(name, scope, repo, days);
  return api('/api/git/tokens', { method: 'POST', body: JSON.stringify({ name, scope, repo, days }) });
}

export function revokeToken(id: string): Promise<void> {
  if (!mode.live) return demo.revokeToken(id);
  return api(`/api/git/tokens/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

// Pull requests (docs/GIT.md). Demo mode shows samples and changes nothing.
export const listPulls = (name: string): Promise<Pull[]> => (mode.live ? api(repoPath(name) + '/pulls') : demoPulls.listPulls(name));
export const getPull = (name: string, n: number): Promise<PullDetail> => (mode.live ? api(`${repoPath(name)}/pulls/${n}`) : demoPulls.getPull(name, n));
export const compare = (name: string, base: string, head: string): Promise<Comparison> =>
  mode.live ? api(repoPath(name) + '/compare' + qs({ base, head })) : demoPulls.compare(name, base, head);
export const openPull = (name: string, p: { title: string; body: string; base: string; head: string }): Promise<PullDetail> =>
  api(repoPath(name) + '/pulls', { method: 'POST', body: JSON.stringify(p) });
export const changePull = (name: string, n: number, change: { title?: string; body?: string; base?: string; state?: 'open' | 'closed' }): Promise<PullDetail> =>
  api(`${repoPath(name)}/pulls/${n}`, { method: 'PUT', body: JSON.stringify(change) });

export const addNote = (name: string, n: number, body: string): Promise<PullDetail> =>
  api(`${repoPath(name)}/pulls/${n}/notes`, { method: 'POST', body: JSON.stringify({ body }) });
export const deleteNote = (name: string, n: number, id: number): Promise<PullDetail> => api(`${repoPath(name)}/pulls/${n}/notes/${id}`, { method: 'DELETE' });

// The dependency check: what osv.dev knows against the versions in the lock files.
export interface DepsResult { at: string; commit: string; files: string[]; packages: number; left?: number; found: { ecosystem: string; name: string; version: string; ids: string[] }[] }
export const getDeps = (name: string): Promise<DepsResult | null> =>
  mode.live ? api<{ last?: DepsResult }>(repoPath(name) + '/deps').then((v) => v.last ?? null) : Promise.resolve(null);
export const checkDeps = (name: string): Promise<DepsResult> => api<{ last: DepsResult }>(repoPath(name) + '/deps/check', { method: 'POST' }).then((v) => v.last);

// The owner's public signing keys.
export interface SigningKey { line: string; fingerprint: string }
export const getSigningKeys = (): Promise<SigningKey[]> => (mode.live ? api<{ list: SigningKey[] }>('/api/git/signing-keys').then((v) => v.list) : Promise.resolve([]));
export const putSigningKeys = (keys: string[]): Promise<SigningKey[]> =>
  api<{ list: SigningKey[] }>('/api/git/signing-keys', { method: 'PUT', body: JSON.stringify({ keys }) }).then((v) => v.list);

// A repository's to-do list. Each call answers with the whole list.
export interface Todo { id: number; text: string; done: boolean; created: string; closed?: string }
const todos = (p: Promise<{ list: Todo[] }>) => p.then((v) => v.list);
export const listTodos = (name: string): Promise<Todo[]> => (mode.live ? todos(api(repoPath(name) + '/todo')) : Promise.resolve([]));
export const addTodo = (name: string, text: string): Promise<Todo[]> => todos(api(repoPath(name) + '/todo', { method: 'POST', body: JSON.stringify({ text }) }));
export const setTodo = (name: string, id: number, change: { text?: string; done?: boolean }): Promise<Todo[]> =>
  todos(api(`${repoPath(name)}/todo/${id}`, { method: 'PUT', body: JSON.stringify(change) }));
/** id 'done' clears every to-do that is ticked. */
export const deleteTodo = (name: string, id: number | 'done'): Promise<Todo[]> => todos(api(`${repoPath(name)}/todo/${id}`, { method: 'DELETE' }));

// Webhooks. An address can hold a key, so only its host comes back, and the name it was given.
export interface Webhook { id: string; host: string; name?: string; signed: boolean; lastAt?: string; lastEvent?: string; lastError?: string }
const hooks = (p: Promise<{ list: Webhook[] }>) => p.then((v) => v.list);
export const listWebhooks = (name: string): Promise<Webhook[]> => (mode.live ? hooks(api(repoPath(name) + '/webhooks')) : Promise.resolve([]));
export const addWebhook = (name: string, url: string, secret: string, label = ''): Promise<Webhook[]> =>
  hooks(api(repoPath(name) + '/webhooks', { method: 'POST', body: JSON.stringify({ url, secret, name: label }) }));
export const deleteWebhook = (name: string, id: string): Promise<Webhook[]> => hooks(api(`${repoPath(name)}/webhooks/${encodeURIComponent(id)}`, { method: 'DELETE' }));
export const testWebhook = (name: string, id: string): Promise<Webhook[]> => hooks(api(`${repoPath(name)}/webhooks/${encodeURIComponent(id)}/test`, { method: 'POST' }));

// Builds (docs/BUILDS.md). Starting and cancelling are confirmed first;
// demo mode shows sample builds and starts nothing.
export const listAllBuilds = (): Promise<BuildRun[]> => (mode.live ? api('/api/git/builds') : demoBuilds.listAllBuilds());
export const listPipelines = (): Promise<{ pipelines: Pipeline[]; secrets: Record<string, string[]> }> =>
  mode.live ? api('/api/git/pipelines') : demoBuilds.listPipelines();
export const listBuilds = (name: string): Promise<BuildRun[]> =>
  mode.live ? api(repoPath(name) + '/builds') : demoBuilds.listBuilds(name);
export const getBuild = (id: string): Promise<BuildRun> =>
  mode.live ? api(`/api/git/builds/${encodeURIComponent(id)}`) : demoBuilds.getBuild(id);
export const getBuildLog = (id: string, from: number): Promise<BuildLog> =>
  mode.live ? api(`/api/git/builds/${encodeURIComponent(id)}/log` + qs({ from })) : demoBuilds.getBuildLog(id, from);
export const getBuildSettings = (name: string): Promise<BuildSettings> =>
  mode.live ? api(repoPath(name) + '/build-settings') : demoBuilds.getBuildSettings(name);
export const listSecrets = (name: string): Promise<SecretInfo[]> =>
  mode.live ? api(repoPath(name) + '/secrets') : demoBuilds.listSecrets(name);
export const putSecret = (name: string, key: string, value: string): Promise<SecretInfo[]> =>
  api(repoPath(name) + '/secrets/' + encodeURIComponent(key), { method: 'PUT', body: JSON.stringify({ value }) });
export const deleteSecret = (name: string, key: string): Promise<SecretInfo[]> =>
  api(repoPath(name) + '/secrets/' + encodeURIComponent(key), { method: 'DELETE' });
// Copies to GitHub or another Git server. A token goes straight to the gateway, like a secret.
export const getMirror = (name: string): Promise<MirrorView> =>
  mode.live ? api(repoPath(name) + '/mirror') : Promise.resolve({ tokenSet: null, default: { mode: 'off' }, repo: { url: '', mode: '' } });
export const putMirrorToken = (value: string): Promise<MirrorView> =>
  api('/api/git/mirror/token', { method: 'PUT', body: JSON.stringify({ value }) });
export const deleteMirrorToken = (): Promise<MirrorView> => api('/api/git/mirror/token', { method: 'DELETE' });
export const putOwnToken = (name: string, user: string, value: string): Promise<MirrorView> =>
  api(repoPath(name) + '/mirror/token', { method: 'PUT', body: JSON.stringify({ user, value }) });
export const deleteOwnToken = (name: string): Promise<MirrorView> => api(repoPath(name) + '/mirror/token', { method: 'DELETE' });
export const pullFromGitHub = (name: string): Promise<{ done: string }> =>
  api(repoPath(name) + '/mirror/pull', { method: 'POST' });
export const copyToGitHub = (name: string): Promise<{ done: string }> =>
  api(repoPath(name) + '/mirror/copy', { method: 'POST' });
export const startBuild = (name: string, ref: string, pipeline = 'build'): Promise<BuildRun> =>
  api(repoPath(name) + '/builds', { method: 'POST', body: JSON.stringify({ ref, pipeline }) });
export const againBuild = (id: string): Promise<BuildRun> =>
  api(`/api/git/builds/${encodeURIComponent(id)}/again`, { method: 'POST' });
export const getStarter = (name: string): Promise<Starter> =>
  mode.live ? api(repoPath(name) + '/starter') : demoBuilds.getStarter(name);
export const cancelBuild = (id: string): Promise<BuildRun> =>
  api(`/api/git/builds/${encodeURIComponent(id)}/cancel`, { method: 'POST' });

/** Links the browser downloads; demo mode has none. */
export const rawUrl = (name: string, ref: string, path: string) => repoPath(name) + '/blob' + qs({ ref, path, raw: 1 });
export const artifactsUrl = (id: string) => `/api/git/builds/${encodeURIComponent(id)}/artifacts`;
export const archiveUrl = (name: string, ref: string, format: 'tar.gz' | 'zip') => repoPath(name) + '/archive' + qs({ ref, format });
export const recordUrl = (id: string, sig = false) => `/api/git/builds/${encodeURIComponent(id)}/record${sig ? '/sig' : ''}`;
export interface BuildKey { signer: string; namespace: string; allowedSigners: string }
export const getBuildKey = (): Promise<BuildKey> =>
  mode.live ? api<BuildKey>('/api/git/build-key') : Promise.resolve({ signer: 'cirrusux-builds', namespace: 'cirrusux-build', allowedSigners: 'cirrusux-builds namespaces="cirrusux-build" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDemoKeyOnlyNotARealOne' });
