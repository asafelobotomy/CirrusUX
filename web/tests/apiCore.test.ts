import { test } from 'node:test';
import assert from 'node:assert/strict';
import { gatewayAfterFailure } from '../src/lib/apiCore.ts';

test('only a static host means the demo', () => {
  assert.equal(gatewayAfterFailure({ status: 404 }), 'demo');
  let notJSON: unknown;
  try {
    JSON.parse('<!doctype html>');
  } catch (err) {
    notJSON = err;
  }
  assert.equal(gatewayAfterFailure(notJSON), 'demo');
});

test('a gateway that fails is unreachable, not the demo', () => {
  for (const status of [401, 403, 500, 502, 503]) assert.equal(gatewayAfterFailure({ status }), 'unreachable');
  assert.equal(gatewayAfterFailure(new TypeError('Failed to fetch')), 'unreachable');
  assert.equal(gatewayAfterFailure(null), 'unreachable');
});
