import { test } from 'node:test';
import assert from 'node:assert/strict';
import { appKey, cleanOptions, daysLeft, needsMessage, newFolders, runningOptions, sourceLabel, type CatalogueApp } from '../src/lib/catalogue.ts';

test('apps are keyed by source and id, so a taken id still lists', () => {
  assert.equal(appKey({ id: 'jellyfin' }), 'built-in/jellyfin');
  assert.equal(appKey({ id: 'jellyfin', source: 'cirrusstore' }), 'cirrusstore/jellyfin');
  assert.notEqual(appKey({ id: 'navidrome', source: 'friends' }), appKey({ id: 'navidrome', source: 'cirrusstore' }));
});

test('sources are named for people', () => {
  assert.equal(sourceLabel(undefined), 'Built in');
  assert.equal(sourceLabel('built-in'), 'Built in');
  assert.equal(sourceLabel('cirrusstore'), 'CirrusStore');
  assert.equal(sourceLabel('friends'), 'friends');
});

test('an app that needs a newer CirrusUX says how to get it', () => {
  assert.equal(needsMessage('0.8.0'), 'This app needs CirrusUX 0.8.0 or newer: run sudo cirrusux-setup upgrade on the server.');
});

const vault: CatalogueApp = {
  id: 'vault', name: 'Vault', description: '', website: '', icon: 'Package', color: '', group: 'Home', image: 'docker.io/acme/vault', tag: '1.0.0', digest: '',
  ports: [{ name: 'web', container: 80, host: 8222, main: true }, { name: 'sync', container: 22, host: 2222 }],
  volumes: [{ name: 'data', path: '/data', kind: 'data' }, { name: 'films', path: '/films', kind: 'media' }],
  env: [{ name: 'TZ', value: '{{tz}}' }, { name: 'SIGNUPS', choices: ['true', 'false'], default: 'true' }],
  devices: [{ path: '/dev/dri', optional: true, why: 'Video' }],
};

test('an installed app starts from the choices it runs with', () => {
  const o = runningOptions(vault, { ports: { sync: 2300 }, media: { films: '/mnt/films' }, env: { SIGNUPS: 'false', GONE: 'x' }, devices: { '/dev/dri': true } });
  assert.deepEqual(o, { ports: { web: 8222, sync: 2300 }, media: { films: '/mnt/films' }, env: { SIGNUPS: 'false' }, devices: { '/dev/dri': true } });
  // Sent back unchanged, it is what the server recorded, less what no longer exists.
  assert.deepEqual(cleanOptions(vault, o), { ports: { sync: 2300 }, media: { films: '/mnt/films' }, env: { SIGNUPS: 'false' }, devices: { '/dev/dri': true } });
  assert.deepEqual(runningOptions(vault, {}, '/srv/media/').media, { films: '/srv/media/films' });
});

test('an update sends a folder only for what a newer definition adds', () => {
  assert.deepEqual(newFolders(vault, { media: { films: '/mnt/films' } }), {});
  assert.deepEqual(newFolders(vault, {}, '/mnt/'), { films: '/mnt/films' });
});

test('days until a catalogue expires', () => {
  const now = new Date('2027-01-01T12:00:00Z');
  assert.equal(daysLeft({}, now), null);
  assert.equal(daysLeft({ expires: '2027-01-31T12:00:00Z' }, now), 30);
  assert.equal(daysLeft({ expires: '2027-01-02T11:00:00Z' }, now), 0);
  assert.equal(daysLeft({ expires: '2026-12-31T12:00:00Z' }, now), -1);
});
