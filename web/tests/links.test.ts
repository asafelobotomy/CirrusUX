import { test } from 'node:test';
import assert from 'node:assert/strict';
import { formatRules, linkify, parseRules, ruleOK } from '../src/lib/git/links.ts';

test('words become links', () => {
  const rules = [{ prefix: 'TICKET-', url: 'https://t.example/browse/TICKET-<num>' }, { prefix: 'T', url: 'https://short.example/<num>' }];
  const got = linkify('Fix TICKET-12 (#3), see T9, not ABC#4 or x/#5 or #6a', 'notes', rules);
  assert.deepEqual(got.filter((p) => p.href).map((p) => [p.text, p.href, !!p.outside]), [
    ['TICKET-12', 'https://t.example/browse/TICKET-12', true],
    ['#3', '#/git/notes/pull/3', false],
    ['T9', 'https://short.example/9', true],
  ]);
  assert.equal(got.map((p) => p.text).join(''), 'Fix TICKET-12 (#3), see T9, not ABC#4 or x/#5 or #6a');
  assert.deepEqual(linkify('nothing here', 'notes'), [{ text: 'nothing here' }]);
});

test('rules as typed', () => {
  const rules = parseRules('TICKET-  https://t.example/<num>\n\n bad javascript:alert(<num>)\n');
  assert.equal(rules.length, 2);
  assert.equal(ruleOK(rules[0]), true);
  assert.equal(ruleOK(rules[1]), false);
  assert.equal(ruleOK({ prefix: 'T-', url: 'https://t.example/x' }), false);
  assert.equal(formatRules([rules[0]]), 'TICKET-=https://t.example/<num>');
});
