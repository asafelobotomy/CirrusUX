// A button without words needs a name: its tip, and what a screen reader says.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { parse } from 'svelte/compiler';

const src = join(import.meta.dirname, '../src');
const files = readdirSync(src, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.svelte'));

interface Node { type?: string; name?: string; start: number; attributes?: Node[]; fragment?: { nodes: Node[] }; data?: string }

function buttons(at: unknown, found: Node[] = []): Node[] {
  if (Array.isArray(at)) for (const n of at) buttons(n, found);
  else if (at && typeof at === 'object') {
    const n = at as Node;
    if (n.type === 'Component' && n.name === 'Button') found.push(n);
    for (const v of Object.values(at)) buttons(v, found);
  }
  return found;
}

test('an icon-only Button has a label, and one with words has none', () => {
  let icons = 0;
  for (const f of files) {
    const text = readFileSync(join(src, f), 'utf8');
    for (const b of buttons(parse(text, { modern: true }).fragment)) {
      const worded = b.fragment!.nodes.some((n) => n.type !== 'SnippetBlock' && n.type !== 'Comment' && !(n.type === 'Text' && !n.data!.trim()));
      const labelled = b.attributes!.some((a) => a.name === 'label');
      const where = `${f}:${text.slice(0, b.start).split('\n').length}`;
      assert.equal(labelled, !worded, `${where} ${worded ? 'has words and a label' : 'is an icon without a label'}`);
      if (!worded) icons++;
    }
  }
  assert.ok(icons > 30, `only ${icons} icon buttons found`);
});
