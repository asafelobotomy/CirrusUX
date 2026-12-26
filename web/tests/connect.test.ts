import { test } from 'node:test';
import assert from 'node:assert/strict';
import { KEY_HERE, SETUPS } from '../src/lib/connect/setup.ts';

test('what an app is given holds the address, and a key only where one is needed', () => {
  const url = 'https://cirrus.example.ts.net/mcp';
  for (const s of SETUPS) {
    const text = s.text(url);
    assert.ok(text.includes(url), s.id);
    if (s.id !== 'address') assert.ok(JSON.parse(text).mcpServers.cirrusux, s.id);
    assert.equal(text.includes(KEY_HERE), !!s.needsKey, s.id);
  }
});
