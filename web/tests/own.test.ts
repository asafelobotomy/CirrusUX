import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { definitionFrom, definitionOf, emptyForm, formFrom, readDefinition, slug, splitImage } from '../src/lib/store/own.ts';
import { containerLabel, ownerOf, tilesFor } from '../src/lib/apps.ts';

const digest = `sha256:${'a'.repeat(64)}`;

test('a name makes an id', () => {
  assert.equal(slug('My App 2'), 'my-app-2');
  assert.equal(slug('  2048! '), '');
  assert.ok(slug('x'.repeat(29) + ' yyyy').length <= 31);
});

test('an image and its version are told apart', () => {
  assert.deepEqual(splitImage('nginx:1.31'), { image: 'nginx', tag: '1.31' });
  assert.deepEqual(splitImage('registry.example:5000/app'), { image: 'registry.example:5000/app', tag: '' });
  assert.deepEqual(splitImage(`ghcr.io/a/b:v1@${digest}`), { image: 'ghcr.io/a/b', tag: 'v1' });
});

test('the form makes a definition and opens again as it was', () => {
  const f = { ...emptyForm(), name: 'My Site', image: 'nginx', tag: '1.31.0', port: 80,
    folders: [{ path: '/a/data', kind: 'own' as const, writable: false }, { path: '/b/data', kind: 'media' as const, writable: true }],
    env: [{ name: 'PASS', value: '{{secret:password}}' }, { name: ' ', value: '' }] };
  const a = definitionFrom(f, 'docker.io/library/nginx', digest);
  assert.equal(a.id, 'my-site');
  assert.equal(a.minVersion, '0.16.0');
  assert.equal(a.ports[0].host, 8080);
  assert.deepEqual(a.volumes.map((v) => v.name), ['data', 'data-2']);
  assert.equal(a.env?.length, 1);
  // Edited, a folder keeps its name: its files are kept under it.
  const again = formFrom({ ...a, source: 'own', serial: 3 })!;
  again.folders[0].path = '/elsewhere';
  again.name = 'Renamed';
  const b = definitionFrom(again, a.image, digest, { ...a, source: 'own', serial: 3 });
  assert.equal(b.id, 'my-site');
  assert.equal(b.volumes[0].name, 'data');
  assert.equal('source' in b || 'serial' in b, false);
});

test('a definition with several containers is edited as text', () => {
  const text = readFileSync(new URL('../../docs/examples/immich.json', import.meta.url), 'utf8');
  const { app, error } = readDefinition(text);
  assert.equal(error, undefined);
  assert.equal(formFrom(app!), null);
  assert.equal(definitionOf(app!).services?.length, 3);
  assert.match(readDefinition('{').error!, /isn't JSON/);
  assert.match(readDefinition('{"id":"x"}').error!, /name is missing/);
});

test("an app's containers belong to it", () => {
  const installed = [{ id: 'immich', name: 'Immich', mainPort: 2283 }];
  assert.equal(ownerOf('immich.database', installed)?.name, 'Immich');
  assert.equal(ownerOf('immich-kiosk', installed), undefined);
  assert.equal(containerLabel('immich.database', installed), 'Immich: database');
  assert.equal(tilesFor([{ name: 'immich', port: 2283 }, { name: 'immich.database', port: 5432 }], installed).length, 1);
});
