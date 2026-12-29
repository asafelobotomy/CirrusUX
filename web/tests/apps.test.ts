import { test } from 'node:test';
import assert from 'node:assert/strict';
import { addressOf, appHost, appName, containerCommand, containerLabel, tilesFor } from '../src/lib/apps.ts';

test('container names map to app names', () => {
  const cases: Record<string, string> = {
    '1Panel-jellyfin-a1B2': 'Jellyfin',
    navidrome: 'Navidrome',
    kavita: 'Kavita',
    tinymediamanager: 'tinyMediaManager',
    'musicbrainz-picard-1': 'Picard',
    nginx_server: 'Nginx_server',
    'cirrus-test': 'Cirrus-test',
    'home-assistant': 'Home Assistant',
  };
  for (const [container, app] of Object.entries(cases)) assert.equal(appName(container), app, container);
});

test('tiles come from containers that publish a port', () => {
  const tiles = tilesFor([
    { name: 'jellyfin', port: 8096 },
    { name: 'musicbrainz-picard-1', port: 5800 },
    { name: 'nginx_server', port: null },
    { name: 'whoami', port: 8000 },
  ]);
  assert.deepEqual(tiles.map((t) => t.name), ['Jellyfin', 'Picard', 'Whoami']);
  assert.equal(tiles[1].https, true);
  assert.equal(tiles[2].icon, 'Package');
  assert.equal(tiles[2].group, 'Apps');
  assert.match(tiles[2].color, /^#[0-9a-f]{6}$/);
});

test("the app store's records make tiles without guessing from names", () => {
  const tiles = tilesFor(
    [{ name: 'home-assistant', port: 8123 }, { name: 'whoami', port: 8000 }],
    [{ id: 'home-assistant', name: 'Home Assistant', mainPort: 18123, https: false }],
    [{ id: 'home-assistant', icon: 'House', color: '#18bcf2', group: 'Home' }],
  );
  assert.deepEqual(tiles.map((t) => [t.name, t.port, t.icon]), [['Home Assistant', 18123, 'House'], ['Whoami', 8000, 'Package']]);
});

test('an app opens at its HTTPS address, and one closed to the network without it nowhere', () => {
  const [a, b, c] = tilesFor([], [
    { id: 'a', name: 'A', mainPort: 8086, url: 'https://homeserver.example.ts.net:8443', options: { local: true } },
    { id: 'b', name: 'B', mainPort: 8087, options: { local: true } },
    { id: 'c', name: 'C', mainPort: 8088 },
  ]);
  assert.equal(addressOf(a, 'homeserver'), 'https://homeserver.example.ts.net:8443/');
  assert.equal(addressOf(b, 'homeserver'), '');
  assert.equal(addressOf(c, 'homeserver'), 'http://homeserver:8088/');
});

test('on the local address apps open on the host the panel was opened on', () => {
  const m = { live: true, local: true, setup: 'single', hostSet: false, server: 'Home Server', serverHost: 'homeserver' };
  assert.equal(appHost(m, '192.0.2.10'), '192.0.2.10');
  assert.equal(appHost(m, '[2001:db8::1]'), '[2001:db8::1]');
  // A tunnel to the panel alone, a tailnet sign-in, a set host and a split setup keep the server's.
  for (const here of ['localhost', '127.0.0.1', '[::1]', '']) assert.equal(appHost(m, here), 'homeserver', here);
  assert.equal(appHost({ ...m, local: false }, 'homeserver.example.ts.net'), 'homeserver');
  assert.equal(appHost({ ...m, hostSet: true, serverHost: 'media.example.net' }, '192.0.2.10'), 'media.example.net');
  assert.equal(appHost({ ...m, setup: 'split' }, '192.0.2.20'), 'homeserver');
  assert.equal(appHost({ ...m, live: false }, '192.0.2.10'), 'homeserver');
});

test('a container is called by its app\'s name', () => {
  const installed = [{ id: 'uptime-kuma', name: 'Uptime Kuma' }];
  assert.equal(containerLabel('uptime-kuma', installed), 'Uptime Kuma');
  assert.equal(containerLabel('uptime-kuma.db', installed), 'Uptime Kuma: db');
  assert.equal(containerLabel('uptime-kuma', []), 'Uptime-kuma');
});

test('a dialog names the command the server runs', () => {
  const installed = [{ id: 'immich', runtime: 'podman' }];
  assert.equal(containerCommand('stop', 'immich', 'podman', installed), 'systemctl stop cirrusux-immich');
  assert.equal(containerCommand('start', 'immich.db', 'podman', installed), 'systemctl start cirrusux-immich.db');
  assert.equal(containerCommand('stop', 'other', 'podman', installed), 'podman stop other');
  assert.equal(containerCommand('restart', 'immich', 'docker', [{ id: 'immich', runtime: 'docker' }]), 'docker restart immich');
  assert.equal(containerCommand('stop', 'x', undefined, []), 'docker stop x');
});
