import assert from 'node:assert/strict';
import { test } from 'node:test';
import { copyArgs, copyProblem, hasAgeKey, readCopy, whereOf, type CopySettings } from '../src/lib/backups/copy.ts';

const sftp: CopySettings = { kind: 'sftp', host: 'nas.example.net', port: 22, user: 'copy', folder: 'backups/home', keep: 14 };
const s3: CopySettings = { kind: 's3', endpoint: 'https://s3.example.com', bucket: 'home-backups', accessKey: 'AK0001', region: '', folder: '', keep: 0 };

test('settings that can be saved, and what stops others', () => {
  assert.equal(copyProblem(sftp, '', false), '');
  assert.equal(copyProblem(s3, 'hush', false), '');
  assert.equal(copyProblem(s3, '', true), '');
  assert.match(copyProblem(s3, '', false), /secret/);
  for (const bad of [{ host: '-o' }, { port: 0 }, { user: '' }, { folder: '' }, { folder: 'a/../b' }, { folder: 'a b' }, { keep: -1 }, { keep: 1.5 }]) assert.notEqual(copyProblem({ ...sftp, ...bad }, '', false), '', JSON.stringify(bad));
  for (const bad of [{ endpoint: 's3.example.com' }, { bucket: 'A' }, { accessKey: '' }, { folder: '/x' }]) assert.notEqual(copyProblem({ ...s3, ...bad }, 'hush', false), '', JSON.stringify(bad));
});

test('arguments leave out what is empty, but say keep 0', () => {
  assert.deepEqual(copyArgs(s3), { mode: 's3', url: 'https://s3.example.com', bucket: 'home-backups', key: 'AK0001', keep: '0' });
  assert.deepEqual(copyArgs(sftp), { mode: 'sftp', name: 'nas.example.net', port: '22', user: 'copy', file: 'backups/home', keep: '14' });
  assert.equal(whereOf(s3), 'home-backups on s3.example.com');
});

test('the report is read, and off is null', () => {
  assert.equal(readCopy(undefined), null);
  assert.equal(readCopy({ settings: sftp, where: 'x' })?.last, null);
  assert.ok(readCopy({ settings: sftp, where: 'x', last: { end: '2026-12-20T03:40:00Z', ok: true, copied: 1, bytes: 1, kept: 1 } })?.last?.end instanceof Date);
});

test('one secret key, alone or in its file', () => {
  const key = `AGE-SECRET-KEY-1${'Q'.repeat(58)}`;
  assert.ok(hasAgeKey(key));
  assert.ok(hasAgeKey(`# public key: age1abc ${key}`));
  assert.ok(!hasAgeKey('age1abc'));
  assert.ok(!hasAgeKey(`${key}\n${key}`));
});
