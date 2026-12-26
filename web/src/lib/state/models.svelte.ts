// The Models page's state: where the chat's models are (docs/CHAT.md).
// Only an owner sees it. A key goes to the gateway and never comes back.
import { api, mode } from '../api.svelte';
import { requestHeaders } from '../apiCore';
import { readEvents } from '../chat/stream';
import type { Budget, ModelRef } from '../chat/types';
import { toast } from './ui.svelte';
import { loadChats } from './chat.svelte';

export interface Kind { id: string; label: string; base: string; local: boolean; key: boolean }
export interface Conn {
  id: string; name: string; kind: string; base: string; models: string[];
  hasKey: boolean; keyHint?: string; local: boolean; ownNetwork: boolean; fromFile: boolean;
}
/** What the owner typed for a connection. */
export interface ConnDraft { name: string; kind: string; base: string; key: string; models: string[]; ownNetwork: boolean }
export interface Found { kind: string; base: string; where: string; models: number }
export interface TestResult {
  models: string[]; sizes?: Record<string, number>; listed: boolean;
  tried: boolean; answered: boolean; tools: boolean; local: boolean; error?: string;
}
export interface Progress { status: string; completed?: number; total?: number }

const KINDS: Kind[] = [
  { id: 'ollama', label: 'Ollama', base: 'http://127.0.0.1:11434/v1', local: true, key: false },
  { id: 'lmstudio', label: 'LM Studio', base: 'http://127.0.0.1:1234/v1', local: true, key: false },
  { id: 'llamacpp', label: 'llama.cpp server', base: 'http://127.0.0.1:9931/v1', local: true, key: false },
  { id: 'anthropic', label: 'Anthropic (Claude)', base: 'https://api.anthropic.com/v1', local: false, key: true },
  { id: 'openai', label: 'OpenAI', base: 'https://api.openai.com/v1', local: false, key: true },
  { id: 'xai', label: 'xAI (Grok)', base: 'https://api.x.ai/v1', local: false, key: true },
  { id: 'gemini', label: 'Google Gemini', base: 'https://generativelanguage.googleapis.com/v1beta/openai', local: false, key: true },
  { id: 'openrouter', label: 'OpenRouter', base: 'https://openrouter.ai/api/v1', local: false, key: true },
  { id: 'compatible', label: 'Another OpenAI-compatible server', base: '', local: false, key: false },
];

export const models = $state({
  loaded: false,
  kinds: KINDS,
  connections: [] as Conn[],
  fallback: null as ModelRef | null,
  budget: { used: 0, limit: 0 } as Budget,
});

export const kindLabel = (id: string): string => models.kinds.find((k) => k.id === id)?.label ?? id;

export async function loadModels(): Promise<void> {
  if (!mode.live) {
    if (!models.loaded) {
      models.connections = [
        { id: 'demo-local', name: 'Ollama on the desktop', kind: 'ollama', base: 'http://desktop:11434/v1', models: ['qwen3:8b'], hasKey: false, local: true, ownNetwork: true, fromFile: false },
        { id: 'demo-hosted', name: 'Anthropic', kind: 'anthropic', base: 'https://api.anthropic.com/v1', models: ['claude-sonnet-5-6'], hasKey: true, keyHint: 'x9Qa', local: false, ownNetwork: false, fromFile: false },
      ];
      models.fallback = { conn: 'demo-local', model: 'qwen3:8b' };
      models.budget = { used: 18_400, limit: 200_000 };
    }
    models.loaded = true;
    return;
  }
  try {
    const r = await api<{ kinds: Kind[]; connections: Conn[]; default: ModelRef; budget: Budget }>('/api/models');
    Object.assign(models, { kinds: r.kinds, connections: r.connections, fallback: r.default?.conn ? r.default : null, budget: r.budget, loaded: true });
  } catch (e) {
    models.loaded = true;
    toast((e as Error).message, 'warn');
  }
}

const changed = () => Promise.all([loadModels(), loadChats()]);

/** Adds a connection (id null) or changes one. Returns why it failed, or ''. */
export async function saveConn(id: string | null, d: ConnDraft): Promise<string> {
  if (!mode.live) {
    const k = models.kinds.find((x) => x.id === d.kind)!;
    const conn: Conn = { id: id ?? `demo-${Date.now()}`, name: d.name || k.label, kind: d.kind, base: d.base || k.base, models: d.models, hasKey: !!d.key || !!models.connections.find((c) => c.id === id)?.hasKey, local: d.ownNetwork, ownNetwork: d.ownNetwork, fromFile: false };
    models.connections = id ? models.connections.map((c) => (c.id === id ? conn : c)) : [...models.connections, conn];
    return '';
  }
  try {
    await api(id ? `/api/models/${id}` : '/api/models', { method: id ? 'PUT' : 'POST', body: JSON.stringify(d) });
    await changed();
    return '';
  } catch (e) {
    return (e as Error).message;
  }
}

export async function removeConn(c: Conn): Promise<void> {
  try {
    if (mode.live) await api(`/api/models/${c.id}`, { method: 'DELETE' });
    else models.connections = models.connections.filter((x) => x.id !== c.id);
    await changed();
    toast(`${c.name} is removed. Conversations that used it are kept.`, 'ok');
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

export async function setDefault(ref: ModelRef): Promise<void> {
  try {
    if (mode.live) await api('/api/models/default', { method: 'PUT', body: JSON.stringify(ref) });
    models.fallback = ref;
    if (mode.live) await changed();
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

/** Looks for model servers on the gateway's machine and the server. */
export async function probe(): Promise<Found[]> {
  if (!mode.live) {
    await new Promise((ok) => setTimeout(ok, 700));
    return [{ kind: 'ollama', base: 'http://127.0.0.1:11434/v1', where: mode.server, models: 2 }];
  }
  try {
    return await api<Found[]>('/api/models/probe', { method: 'POST' });
  } catch {
    return [];
  }
}

/** Tries a connection; with a model, also asks that model a question. */
export async function testConn(d: ConnDraft, id?: string, model?: string): Promise<TestResult> {
  if (!mode.live) {
    await new Promise((ok) => setTimeout(ok, 800));
    const local = models.kinds.find((k) => k.id === d.kind)?.local ?? false;
    const list = local ? ['qwen3:8b', 'gemma3:4b'] : ['claude-haiku-5-5', 'claude-sonnet-5-6'];
    return { models: list, sizes: local ? { 'qwen3:8b': 5.2e9, 'gemma3:4b': 3.3e9 } : undefined, listed: true, tried: !!model, answered: !!model, tools: !!model, local };
  }
  try {
    return await api<TestResult>('/api/models/test', { method: 'POST', body: JSON.stringify({ ...d, id, model }) });
  } catch (e) {
    return { models: [], listed: false, tried: false, answered: false, tools: false, local: false, error: (e as Error).message };
  }
}

/** Has an Ollama server download a model. Returns why it failed, or ''. */
export async function pull(id: string, model: string, on: (p: Progress) => void, signal: AbortSignal): Promise<string> {
  if (!mode.live) {
    for (let i = 0; i <= 20 && !signal.aborted; i++) {
      on({ status: 'downloading', completed: i * 26e7, total: 52e8 });
      await new Promise((ok) => setTimeout(ok, 150));
    }
    if (signal.aborted) return 'stopped';
    models.connections = models.connections.map((c) => (c.id === id && !c.models.includes(model) ? { ...c, models: [...c.models, model] } : c));
    return '';
  }
  const init = { method: 'POST', body: JSON.stringify({ model }) };
  try {
    const res = await fetch(`/api/models/${id}/pull`, { ...init, headers: requestHeaders(init), credentials: 'same-origin', cache: 'no-store', signal });
    if (!res.ok) return (await res.text()).trim() || res.statusText;
    let failed = 'the download ended before it finished';
    await readEvents(res, ({ event, data }) => {
      if (event === 'progress') on(data as Progress);
      else if (event === 'error') failed = (data as { error: string }).error;
      else if (event === 'done') failed = '';
    });
    await changed();
    return failed;
  } catch (e) {
    return signal.aborted ? 'stopped' : (e as Error).message;
  }
}
