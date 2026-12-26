// The chat in the demo (no gateway): two sample models and canned answers.
import type { ChatModel } from '../chat/types';

export const DEMO_MODELS: ChatModel[] = [
  { conn: 'demo-local', model: 'qwen3:8b', from: 'Ollama on the desktop', local: true },
  { conn: 'demo-hosted', model: 'claude-sonnet-5-6', from: 'Anthropic', local: false },
];

/** An answer to a question that isn't about the server. */
export const DEMO_GENERAL = `This is the demo, so no model is answering: on a real server this text would come from the model you picked, written out as it arrives.

A real answer can use **Markdown**, which the page draws:

- lists like this one
- \`inline code\`, and links such as https://example.org

\`\`\`sh
# code blocks, with a button to copy them
df -h /mnt/media
\`\`\`

| Model | Where it runs |
|---|---|
| qwen3:8b | Your own hardware |
| claude-sonnet-5-6 | Anthropic's service |

Ask about the server (backups, space, what woke it) to see it look things up.`;
