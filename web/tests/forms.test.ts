// Enter in a form's field presses its first submit button. A Button is a
// plain one unless it says type="submit", so Cancel can't be that button.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { parse } from 'svelte/compiler';

const src = join(import.meta.dirname, '../src');
const files = readdirSync(src, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.svelte'));

interface Node { type?: string; name?: string; start: number; end: number; attributes?: Node[] }

function find(at: unknown, want: (n: Node) => boolean, found: Node[] = []): Node[] {
  if (Array.isArray(at)) for (const n of at) find(n, want, found);
  else if (at && typeof at === 'object') {
    const n = at as Node;
    if (want(n)) found.push(n);
    for (const v of Object.values(at)) find(v, want, found);
  }
  return found;
}

test('a Button is a plain button unless it says submit', () => {
  const text = readFileSync(join(src, 'lib/components/Button.svelte'), 'utf8');
  assert.match(text, /type = 'button'/);
  assert.match(text, /<button\s[^>]*\{type\}/);
});

test("every form has a button that says it is the form's submit", () => {
  let forms = 0;
  for (const f of files) {
    const text = readFileSync(join(src, f), 'utf8');
    for (const form of find(parse(text, { modern: true }).fragment, (n) => n.type === 'RegularElement' && n.name === 'form')) {
      const where = `${f}:${text.slice(0, form.start).split('\n').length}`;
      const all = find(form, (n) => (n.type === 'Component' && n.name === 'Button') || (n.type === 'RegularElement' && n.name === 'button'));
      const type = (b: Node) => { const a = b.attributes!.find((x) => x.name === 'type'); return a ? text.slice(a.start, a.end) : ''; };
      assert.ok(all.some((b) => type(b) === 'type="submit"'), `${where} needs a type="submit" button`);
      for (const b of all) if (b.name === 'button') assert.notEqual(type(b), '', `${where} has a <button> without a type: it would submit the form`);
      forms++;
    }
  }
  assert.ok(forms > 40, `only ${forms} forms found`);
});
