import { test } from 'node:test';
import assert from 'node:assert/strict';
import { appKey, cleanOptions, daysLeft, defaultOptions, folderFor, needsMessage, newFolders, ownFolders, placesFor, runningOptions, sourceLabel, suggestedHTTPS, tailnetPort, type AppDefaults, type CatalogueApp } from '../src/lib/catalogue.ts';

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
  assert.deepEqual(o, { ports: { web: 8222, sync: 2300 }, media: { films: '/mnt/films' }, places: {}, env: { SIGNUPS: 'false' }, devices: { '/dev/dri': true } });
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

const defaults: AppDefaults = {
  folders: [{ key: 'music', label: 'Music', folder: '/mnt/pool/Music', set: true }],
  places: [{ path: '/srv/apps', free: 1 }, { path: '/mnt/big/apps', free: 2 }], data: '/mnt/big/apps', cache: '/srv/apps',
};

test('a new app starts from the owner\'s folders and disks', () => {
  assert.equal(folderFor('music', defaults, '/srv/media'), '/mnt/pool/Music');
  assert.equal(folderFor('films', defaults, '/srv/media/'), '/srv/media/films');
  const o = defaultOptions(vault, '/srv/media', defaults);
  assert.deepEqual(o.places, { data: '/mnt/big/apps' });
  assert.deepEqual(ownFolders(vault, o, '/srv/apps'), [{ dir: '/mnt/big/apps/vault', holds: 'data' }]);
  // One place: nothing to pick, nothing sent.
  assert.deepEqual(placesFor(vault, { ...defaults, places: defaults.places.slice(0, 1) }), {});
  assert.deepEqual(placesFor(vault, null), {});
});

test('an installed app keeps its disk whatever the defaults are now', () => {
  assert.deepEqual(runningOptions(vault, { places: { data: '/mnt/big/apps' } }).places, { data: '/mnt/big/apps' });
  assert.deepEqual(runningOptions(vault, {}).places, {});
});

test("an app's address is kept when something else changes, and an empty port isn't off", () => {
  const o = runningOptions(vault, { tailnet: 8443, local: true });
  assert.equal(cleanOptions(vault, o).tailnet, 8443);
  assert.equal(cleanOptions(vault, o).local, true);
  assert.equal(cleanOptions(vault, { ...o, tailnet: null as unknown as undefined }).tailnet, 1);
  assert.ok(!('tailnet' in cleanOptions(vault, { ...o, tailnet: undefined })));
  assert.equal(tailnetPort([8086, 8444]), 8445);
});

test('an app that only works over HTTPS starts with an address on the tailnet', () => {
  const app = { needsHTTPS: true, ports: [{ name: 'web', container: 80, host: 8222, main: true }] } as CatalogueApp;
  const net = { name: 'homeserver.example.ts.net' };
  assert.equal(suggestedHTTPS(app, net, [8444]), 8445);
  assert.equal(suggestedHTTPS({ ...app, needsHTTPS: undefined }, net, []), undefined);
  assert.equal(suggestedHTTPS(app, { ...net, problem: 'no certificates' }, []), undefined);
  assert.equal(suggestedHTTPS(app, undefined, []), undefined);
});
