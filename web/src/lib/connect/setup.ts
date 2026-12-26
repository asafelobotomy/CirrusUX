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
    steps: 'In LM Studio, open Program, Install, Edit mcp.json and paste this. A page here then asks you to approve it.',
    text: (url) => servers({ url }),
  },
  {
    id: 'claude', label: 'Claude Desktop',
    steps: "In Claude Desktop, open Settings, Developer, Edit Config, paste this and restart. It needs Node.js on that computer. A page here then asks you to approve 'MCP CLI Proxy', the bridge it uses.",
    text: (url) => servers({ command: 'npx', args: ['-y', 'mcp-remote', url] }),
  },
  {
    id: 'address', label: 'Another app, with sign-in',
    steps: 'Paste the address where the app asks for a remote MCP server (Streamable HTTP). A page here then asks you to approve it.',
    text: (url) => url,
  },
  {
    id: 'key', label: 'Another app, with a key', needsKey: true,
    steps: "For an app that can't open a sign-in page. Create a key below and use it as the bearer token. Setting names may differ.",
    text: (url, key = KEY_HERE) => servers({ url, headers: { Authorization: `Bearer ${key}` } }),
  },
];
