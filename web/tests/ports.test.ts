import { test } from 'node:test';
import assert from 'node:assert/strict';
import { portProblem, takenPorts } from '../src/lib/store/ports.ts';
import { plainLine } from '../src/lib/format.ts';
import { sourceNote } from '../src/lib/catalogue.ts';

test('a port field says the range and who has a port already', () => {
  const installed = [
    { id: 'navidrome', name: 'Navidrome', mainPort: 4533 },
    { id: 'kuma', name: 'Uptime Kuma', mainPort: 3001, options: { ports: { web: 3001, extra: 3002 }, tailnet: 8444 } },
  ];
  const containers = [{ name: 'navidrome', app: 'Navidrome', port: 4533 }, { name: 'kuma.db', app: 'Uptime Kuma: db', port: 5432 }, { name: 'other', app: 'Other', port: 9000 }];
  const taken = takenPorts('new', installed, containers, 8443);
  assert.equal(portProblem(4533, taken), 'Navidrome already uses 4533. Choose another.');
  assert.equal(portProblem(8443, taken), 'CirrusUX already uses 8443. Choose another.');
  assert.equal(portProblem(8444, taken), 'Uptime Kuma already uses 8444. Choose another.');
  assert.equal(portProblem(9000, taken), 'Other already uses 9000. Choose another.');
  assert.equal(portProblem(3003, taken), '');
  for (const bad of [null, undefined, '', 22, 80, 99999, 3000.5]) assert.equal(portProblem(bad, taken), 'Use a number from 1024 to 65535.', String(bad));
  // An app's own ports don't stand in its way when its settings change.
  const own = takenPorts('kuma', installed, containers);
  assert.equal(portProblem(3002, own), '');
  assert.equal(portProblem(5432, own), '');
  assert.equal(portProblem(8443, own), '');
});

test('log lines lose the colour codes of a terminal', () => {
  assert.equal(plainLine('\x1b[36m2026-12-28\x1b[0m [\x1b[32mSERVER\x1b[0m] \x1b[36mINFO:\x1b[0m up\r'), '2026-12-28 [SERVER] INFO: up');
  assert.equal(plainLine('plain [36m text'), 'plain [36m text');
});

test('only apps from elsewhere say where they are from', () => {
  assert.equal(sourceNote(undefined), '');
  assert.equal(sourceNote('built-in'), '');
  assert.equal(sourceNote('cirrusstore'), '');
  assert.equal(sourceNote('own'), 'your own');
  assert.equal(sourceNote('friends'), 'from friends');
});
