// What the gateway keeps for the chat (internal/gateway/chat_store.go).

export interface ModelRef { conn: string; model: string }

/** A model someone can pick. */
export interface ChatModel extends ModelRef {
  /** The connection's name. */
  from: string;
  /** It runs on the owner's own network. */
  local: boolean;
}

export interface Proposed { action: string; label: string; args?: Record<string, string> }

export interface ChatMsg {
  role: 'user' | 'assistant';
  text: string;
  at: string;
  tools?: string[];
  proposal?: Proposed | null;
  cached?: boolean;
  error?: boolean;
  stopped?: boolean;
  noTools?: boolean;
  model?: string;
  local?: boolean;
  tokens?: number;
  ms?: number;
  /** Only on the page: the gateway refused it, so it isn't saved. */
  unsent?: boolean;
}

export interface ChatInfo { id: string; title: string; updated: string; count: number }

export interface ChatDoc { id: string; title: string; updated: string; model: ModelRef; messages: ChatMsg[] }

export interface Budget { used: number; limit: number }

export const sameModel = (a: ModelRef | null | undefined, b: ModelRef | null | undefined): boolean =>
  !!a && !!b && a.conn === b.conn && a.model === b.model;
