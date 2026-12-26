// The Chat page's state: the person's saved conversations, the one that is
// open, and the answer being written. Live, the gateway keeps them and
// streams answers (docs/CHAT.md); the demo keeps them in this tab.
import { api, ApiError, mode } from '../api.svelte';
import { requestHeaders } from '../apiCore';
import { readEvents } from '../chat/stream';
import { sameModel, type Budget, type ChatDoc, type ChatInfo, type ChatModel, type ChatMsg, type ModelRef } from '../chat/types';
import { DEMO_GENERAL, DEMO_MODELS } from '../demo/chat';
import { demoAnswer } from './assistant.svelte';
import { go, toast, ui } from './ui.svelte';

export const chats = $state({
  loaded: false,
  list: [] as ChatInfo[],
  models: [] as ChatModel[],
  fallback: null as ModelRef | null,
  /** Switched off in Settings, though a model is set up. */
  off: false,
  budget: { used: 0, limit: 0 } as Budget,
  /** The open conversation; null is a new one nobody has written in yet. */
  current: null as ChatDoc | null,
  /** The model a new conversation will use. */
  pick: null as ModelRef | null,
  busy: false,
  /** The answer so far, while it is being written. */
  writing: { text: '', thinking: '', tools: [] as string[] },
});

let stopper: AbortController | null = null;
const demoDocs = new Map<string, ChatDoc>();

/** The model in use: the open conversation's, or the pick for a new one. */
export function modelNow(): ChatModel | null {
  const ref = chats.current?.model ?? chats.pick ?? chats.fallback;
  return chats.models.find((m) => sameModel(m, ref)) ?? chats.models[0] ?? null;
}

export async function loadChats(): Promise<void> {
  if (!mode.live) {
    chats.models = DEMO_MODELS;
    chats.fallback = DEMO_MODELS[0];
    chats.budget = { used: 18_400, limit: 200_000 };
    chats.loaded = true;
    return;
  }
  try {
    const r = await api<{ chats: ChatInfo[]; models: ChatModel[]; default: ModelRef; off: boolean; budget: Budget }>('/api/chat');
    Object.assign(chats, { list: r.chats, models: r.models, fallback: r.default?.conn ? r.default : null, off: r.off, budget: r.budget, loaded: true });
  } catch (e) {
    chats.loaded = true;
    toast((e as Error).message, 'warn');
  }
}

/** Opens a saved conversation; an empty id starts a new one. */
export async function openChat(id: string): Promise<void> {
  if (chats.busy && chats.current?.id !== id) stopAnswer();
  if (!id) {
    chats.current = null;
    return;
  }
  if (chats.current?.id === id) return;
  if (!mode.live) {
    chats.current = demoDocs.get(id) ?? null;
    return;
  }
  try {
    chats.current = await api<ChatDoc>(`/api/chat/${id}`);
  } catch (e) {
    chats.current = null;
    toast((e as Error).message, 'warn');
  }
}

async function create(model: ModelRef | null): Promise<ChatDoc> {
  if (mode.live) return api<ChatDoc>('/api/chat', { method: 'POST', body: JSON.stringify({ model }) });
  const doc: ChatDoc = { id: Math.random().toString(16).slice(2, 18).padEnd(16, '0'), title: '', updated: new Date().toISOString(), model: model ?? DEMO_MODELS[0], messages: [] };
  demoDocs.set(doc.id, doc);
  return doc;
}

/** Picks the model: for the open conversation, or the next new one. */
export async function setModel(ref: ModelRef): Promise<void> {
  chats.pick = ref;
  const c = chats.current;
  if (!c || sameModel(c.model, ref)) return;
  c.model = ref;
  if (!mode.live) return;
  try {
    await api(`/api/chat/${c.id}`, { method: 'PATCH', body: JSON.stringify({ model: ref }) });
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

function listed(doc: ChatDoc): void {
  const info: ChatInfo = { id: doc.id, title: doc.title, updated: new Date().toISOString(), count: doc.messages.length };
  chats.list = [info, ...chats.list.filter((c) => c.id !== doc.id)];
}

/**
 * Sends a message and shows the answer as it is written. from cuts the
 * conversation back to that message first: an edit, or asking again.
 */
export async function sendMessage(text: string, from?: number): Promise<void> {
  if (chats.busy || !text.trim()) return;
  let doc = chats.current;
  try {
    if (!doc) {
      doc = await create(chats.pick ?? chats.fallback);
      chats.current = doc;
      doc = chats.current!;
      // The address names it from the start, so a reload comes back here.
      if (ui.route === 'chat') go('chat', doc.id);
    }
  } catch (e) {
    toast((e as Error).message, 'warn');
    return;
  }
  // A message the gateway never took isn't in its copy: send it as new.
  const unsent = from !== undefined && doc.messages.findIndex((m) => m.unsent) >= 0 && doc.messages.findIndex((m) => m.unsent) <= from;
  if (from !== undefined) doc.messages = doc.messages.slice(0, from);
  if (unsent) {
    doc.messages = doc.messages.filter((m) => !m.unsent && !(m.error && !m.model));
    from = undefined;
  }
  doc.messages.push({ role: 'user', text: text.trim(), at: new Date().toISOString() });
  if (!doc.title) doc.title = text.trim().replace(/\s+/g, ' ').slice(0, 60);
  listed(doc);
  chats.busy = true;
  chats.writing = { text: '', thinking: '', tools: [] };
  stopper = new AbortController();
  const fail = (why: string) => doc.messages.push({ role: 'assistant', text: why, at: new Date().toISOString(), error: true });
  try {
    if (mode.live) await ask(doc, text.trim(), from, fail);
    else await pretend(doc, text.trim());
  } catch (e) {
    if (stopper.signal.aborted) {
      if (chats.writing.text) doc.messages.push({ role: 'assistant', text: chats.writing.text, at: new Date().toISOString(), stopped: true, tools: chats.writing.tools });
    } else fail(e instanceof ApiError ? e.message : `The connection to the gateway dropped before the answer finished. What was written is kept: open the conversation again to see it.`);
  }
  chats.busy = false;
  chats.writing = { text: '', thinking: '', tools: [] };
  listed(doc);
}

async function ask(doc: ChatDoc, text: string, from: number | undefined, fail: (why: string) => void): Promise<void> {
  const init = { method: 'POST', body: JSON.stringify({ text, from }) };
  const res = await fetch(`/api/chat/${doc.id}/messages`, { ...init, headers: requestHeaders(init), credentials: 'same-origin', cache: 'no-store', signal: stopper!.signal });
  if (!res.ok) {
    // Nothing was saved: the message stays on the page so it can be sent again.
    doc.messages.at(-1)!.unsent = true;
    fail((await res.text()).trim() || res.statusText);
    return;
  }
  let done = false;
  await readEvents(res, ({ event, data }) => {
    const d = data as { text?: string; tool?: string; title?: string; messages?: ChatMsg[]; budget?: Budget };
    if (event === 'text') chats.writing.text += d.text ?? '';
    else if (event === 'thinking') chats.writing.thinking += d.text ?? '';
    else if (event === 'tool' && d.tool) chats.writing.tools.push(d.tool);
    else if (event === 'start' && d.title) doc.title = d.title;
    else if (event === 'done') {
      done = true;
      if (d.messages) doc.messages = d.messages;
      if (d.budget) chats.budget = d.budget;
    }
  });
  if (!done) throw new Error('ended early');
}

/** The demo writes a canned answer out a few words at a time. */
async function pretend(doc: ChatDoc, text: string): Promise<void> {
  const m = demoAnswer(text);
  const full = m?.text ?? DEMO_GENERAL;
  const model = modelNow();
  await wait(500);
  for (const t of m?.tools ?? []) {
    chats.writing.tools.push(t);
    await wait(250);
  }
  for (const piece of full.match(/\S+\s*/g) ?? []) {
    chats.writing.text += piece;
    await wait(22);
  }
  doc.messages.push({ role: 'assistant', text: full, at: new Date().toISOString(), tools: m?.tools, cached: m?.cached, model: model?.model, local: model?.local, tokens: Math.round(full.length / 3), ms: 900 + full.length * 6 });
}

const wait = (ms: number) =>
  new Promise<void>((ok, stop) => {
    const t = setTimeout(ok, ms);
    stopper?.signal.addEventListener('abort', () => { clearTimeout(t); stop(new Error('stopped')); }, { once: true });
  });

export function stopAnswer(): void {
  stopper?.abort();
}

export async function renameChat(id: string, title: string): Promise<void> {
  try {
    if (mode.live) await api(`/api/chat/${id}`, { method: 'PATCH', body: JSON.stringify({ title }) });
    chats.list = chats.list.map((c) => (c.id === id ? { ...c, title } : c));
    if (chats.current?.id === id) chats.current.title = title;
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

export async function deleteChat(id: string): Promise<void> {
  try {
    if (mode.live) await api(`/api/chat/${id}`, { method: 'DELETE' });
    demoDocs.delete(id);
    chats.list = chats.list.filter((c) => c.id !== id);
    if (chats.current?.id === id) chats.current = null;
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

export async function deleteAllChats(): Promise<void> {
  try {
    if (mode.live) await api('/api/chat', { method: 'DELETE' });
    demoDocs.clear();
    chats.list = [];
    chats.current = null;
    toast('Every saved conversation is deleted.', 'ok');
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}
