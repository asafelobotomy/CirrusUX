// What to paste into a desktop app so it reaches the panel's MCP server
// (docs/MCP.md).

export interface AppSetup {
  id: string;
  label: string;
  /** Where it goes. */
  steps: string;
  /** The text to paste, for this address (and key, where the app needs one). */
  text: (url: string, key?: string) => string;
  /** It can't sign in by itself, so it needs a key made on this page. */
  needsKey?: boolean;
}

const servers = (entry: object): string => JSON.stringify({ mcpServers: { cirrusux: entry } }, null, 2);

/** Stands where the key goes until one is made. */
export const KEY_HERE = 'PASTE-THE-KEY-HERE';

export const SETUPS: AppSetup[] = [
  {
    id: 'lmstudio', label: 'LM Studio',
    steps: 'In LM Studio, open the Program tab, choose Install, then Edit mcp.json, and paste this. It opens a page here that asks you to let it in. The model itself runs on your computer.',
    text: (url) => servers({ url }),
  },
  {
    id: 'claude', label: 'Claude Desktop',
    steps: "In Claude Desktop, open Settings, Developer, Edit Config, paste this and restart the app. It needs Node.js on that computer, because Claude's own connectors only reach servers on the open internet. A page here then asks you to let in 'MCP CLI Proxy', which is the bridge this uses.",
    text: (url) => servers({ command: 'npx', args: ['-y', 'mcp-remote', url] }),
  },
  {
    id: 'address', label: 'Any app that takes an address',
    steps: 'Paste the address where the app asks for a remote MCP server (Streamable HTTP). If it can sign in, it opens a page here that asks you to let it in.',
    text: (url) => url,
  },
  {
    id: 'key', label: 'An app that takes a key', needsKey: true,
    steps: "For an app that can't open a sign-in page. Make a key below, and give it to the app as a bearer token. The names in its settings file may differ a little.",
    text: (url, key = KEY_HERE) => servers({ url, headers: { Authorization: `Bearer ${key}` } }),
  },
];
