import { test } from 'node:test';
import assert from 'node:assert/strict';
import { filePath, inline, markdown } from '../src/lib/git/markdown.ts';

test('headings, paragraphs, lists, code, tables and rules', () => {
  const b = markdown('# Notes\n\nTwo lines\nof one paragraph.\n\n- a\n  - b\n1. c\n\n```sh\n# not a heading\n```\n\n| A | B |\n|---|---|\n| 1 |\n\n---\n\nTitle\n=====\n> quoted\n> text\n');
  assert.deepEqual(b.map((x) => x.kind), ['heading', 'para', 'list', 'code', 'table', 'rule', 'heading', 'quote']);
  assert.deepEqual(b[1], { kind: 'para', text: [{ kind: 'text', text: 'Two lines of one paragraph.' }] });
  const list = b[2];
  assert.ok(list.kind === 'list');
  assert.deepEqual(list.items.map((i) => [i.depth, i.mark]), [[0, '•'], [1, '•'], [0, '1.']]);
  assert.deepEqual(b[3], { kind: 'code', text: '# not a heading' });
  const table = b[4];
  assert.ok(table.kind === 'table');
  assert.equal(table.rows[0].length, 2);
});

test('only web addresses and files in the repository become links', () => {
  const kinds = (s: string) => inline(s, 'docs').map((x) => x.kind);
  assert.deepEqual(inline('[a](https://example.org/x)'), [{ kind: 'link', text: 'a', href: 'https://example.org/x' }]);
  assert.deepEqual(inline('[guide](../GUIDE.md#top)', 'docs'), [{ kind: 'file', text: 'guide', path: 'GUIDE.md' }]);
  for (const bad of ['javascript:alert(1)', 'JaVaScRiPt:alert(1)', 'data:text/html,x', '//example.org/x', '../../../etc/passwd', 'vbscript:x', '#top'])
    assert.ok(kinds(`[x](${bad})`).every((k) => k === 'text'), bad);
  assert.deepEqual(inline('See https://example.org/a.'), [{ kind: 'text', text: 'See ' }, { kind: 'link', text: 'https://example.org/a', href: 'https://example.org/a' }, { kind: 'text', text: '.' }]);
});

test('tags stay text, and a picture is its description', () => {
  assert.deepEqual(inline('<img src=x onerror=alert(1)>'), [{ kind: 'text', text: '<img src=x onerror=alert(1)>' }]);
  assert.deepEqual(inline('![A cat](https://example.org/cat.png)'), [{ kind: 'text', text: 'A cat' }]);
  assert.deepEqual(inline('`<b>` and **bold** and *slanted* and snake_case_name 2*3*4').map((x) => x.kind), ['code', 'text', 'strong', 'text', 'em', 'text']);
});

test('a file path never leaves the repository', () => {
  assert.equal(filePath('a/./b.md', 'x/y'), 'x/y/a/b.md');
  assert.equal(filePath('/top.md', 'x/y'), 'top.md');
  assert.equal(filePath('../../../up.md', 'x/y'), null);
  assert.equal(filePath('%E0%A4%A', ''), null);
});

test('a long or odd file is read in good time', () => {
  const t = Date.now();
  markdown('*'.repeat(20_000) + '\n' + '['.repeat(20_000) + '\n' + '_a'.repeat(10_000) + '\n' + '`'.repeat(20_001));
  assert.ok(Date.now() - t < 2000, `${Date.now() - t} ms`);
});
