import test from 'node:test';
import assert from 'node:assert/strict';
import { dirOf, freeName, fromSub, kindOf, mayChangeAt, nameProblem, names, pickBy, rwx, sorted, specialDigit, specialNote, toSub, trail, typeOf, within, withMode, type Entry } from '../src/lib/files/files.ts';
import { sftpHosts, toCSV, week, wentWrong, type Transfer } from '../src/lib/files/transfers.ts';

test('a folder survives the page address, whatever is in its name', () => {
  for (const p of ['/srv/media/TV Shows', '/srv/a#b/50% off?', '/srv/ünï']) assert.equal(fromSub(toSub(p)), p);
  assert.equal(fromSub('%zz'), '');
  assert.equal(fromSub(''), '');
});
test('paths', () => {
  assert.equal(dirOf('/srv'), '/');
  assert.ok(within('/srv/media/x', '/srv/media'));
  assert.ok(!within('/srv/media2', '/srv/media'));
  assert.deepEqual(trail('Media', '/srv/media', '/srv/media/TV/One').map((t) => t.path), ['/srv/media', '/srv/media/TV', '/srv/media/TV/One']);
});
test('names that cannot be used are refused before they are sent', () => {
  assert.equal(nameProblem('ok.txt', []), '');
  for (const n of ['', '.', '..', 'a/b', 'a\nb', 'é'.repeat(128)]) assert.notEqual(nameProblem(n, []), '', JSON.stringify(n));
  assert.match(nameProblem('.dotfolder', []), /hidden and locked/, 'the server locks dot names, so the dialog says so first');
  assert.notEqual(nameProblem('x', ['x']), '');
});
test('permissions in words and in digits', () => {
  assert.equal(rwx('640'), 'rw-r-----');
  assert.equal(rwx('775', 'g'), 'rwxrwsr-x', 'a set-group folder reads as ls shows it');
  assert.equal(rwx('644', 'ugt'), 'rwSr-Sr-T');
  assert.equal(specialDigit('g') + '770', '2770');
  assert.equal(specialDigit(''), '');
  assert.match(specialNote('g', true), /kept/);
  assert.equal(specialNote('', true), '');
  assert.match(specialNote('u', false), /takes that away/);
  assert.equal(withMode('644', false, 1, 'change', true), '664');
  assert.equal(withMode('755', true, 2, 'read', false), '750');
  assert.equal(withMode('750', true, 2, 'change', true), '757');
  assert.equal(withMode('755', false, 1, 'change', false), '755', 'a program stays one');
  assert.equal(withMode('777', false, 2, 'change', false), '775');
});
test('chosen folders bound what may be changed', () => {
  const f = [{ path: '/srv/media', change: false }, { path: '/srv/media/Scans', change: true }];
  assert.ok(mayChangeAt('own', f, '/srv/media/Scans/2026'));
  assert.ok(!mayChangeAt('own', f, '/srv/media/Music'));
  assert.ok(!mayChangeAt('look', f, '/srv/media/Scans'));
  assert.ok(mayChangeAt('all', [], '/srv'));
});
test('folders come first however a list is sorted', () => {
  const e = (name: string, type: Entry['type'], size: number) => ({ name, type, size, modified: '2026-01-01T00:00:00Z' }) as Entry;
  const l = [e('b10', 'file', 1), e('z', 'folder', 0), e('b2', 'file', 5)];
  assert.deepEqual(sorted(l, 'name', false).map((x) => x.name), ['z', 'b2', 'b10']);
  assert.deepEqual(sorted(l, 'size', true).map((x) => x.name), ['z', 'b2', 'b10']);
  assert.equal(kindOf({ name: 'Film.MKV.part', type: 'file' }), 'video');
});
test('a week of transfers, by the day in the panel zone', () => {
  const mid = (d: Date) => new Date(Math.floor(d.getTime() / 864e5) * 864e5);
  const t = (at: string, o: Partial<Transfer> = {}): Transfer => ({ at, who: 'a', received: true, path: '/x', bytes: 10, via: 'SFTP', ...o });
  const w = week([t('2026-11-01T09:00:00Z'), t('2026-11-01T10:00:00Z', { received: false, bytes: 3 }), t('2026-11-01T11:00:00Z', { failed: true }), t('2026-10-26T00:00:00Z'), t('2026-10-25T23:59:00Z')], new Date('2026-11-01T20:00:00Z'), mid);
  assert.equal(w.length, 7);
  assert.deepEqual([w[6].received, w[6].sent, w[6].files, w[0].received], [10, 3, 2, 10]);
});
test('a stopped transfer is not a failed one', () => {
  const t = (o: Partial<Transfer>): Transfer => ({ at: '2026-11-01T09:00:00Z', who: 'a', received: true, path: '/x', bytes: 0, via: 'Panel', ...o });
  const stopped = t({ failed: true, stopped: true, error: 'Stopped before it finished' });
  assert.equal(wentWrong(stopped), false);
  assert.equal(wentWrong(t({ failed: true })), true);
  assert.equal(wentWrong(t({})), false);
  assert.match(toCSV([stopped]), /"stopped"\r\n$/);
  const mid = (d: Date) => new Date(Math.floor(d.getTime() / 864e5) * 864e5);
  assert.equal(week([stopped], new Date('2026-11-01T20:00:00Z'), mid)[6].files, 0, 'nor one that got through');
});
test('SFTP is offered at the address the page is open on, where that is the server', () => {
  assert.deepEqual(sftpHosts('homeserver', 'single', '192.0.2.10'), ['homeserver', '192.0.2.10']);
  assert.deepEqual(sftpHosts('homeserver', 'single', 'homeserver'), ['homeserver']);
  assert.deepEqual(sftpHosts('homeserver', 'split', 'gateway.example'), ['homeserver'], 'a gateway is another machine');
  assert.deepEqual(sftpHosts('homeserver', 'single', '127.0.0.1'), ['homeserver']);
  assert.deepEqual(sftpHosts('homeserver', 'single', ''), ['homeserver']);
});
test('the downloaded list cannot run as a formula', () => {
  const csv = toCSV([{ at: 'x', who: '=cmd()', received: true, path: '/a "b"', bytes: 1, via: 'FTPS' }]);
  assert.match(csv, /"'=cmd\(\)"/);
  assert.match(csv, /"\/a ""b"""/);
});

test('a copy gets a free name, before the ending', () => {
  assert.equal(freeName('a.txt', []), 'a.txt');
  assert.equal(freeName('a.txt', ['a.txt']), 'a (2).txt');
  assert.equal(freeName('a (2).txt', ['a.txt', 'a (2).txt']), 'a (3).txt');
  assert.equal(freeName('b.tar.gz', ['b.tar.gz']), 'b (2).tar.gz');
  assert.equal(freeName('Season 1.5', ['Season 1.5'], true), 'Season 1.5 (2)', 'a folder has no ending');
  assert.equal(freeName('README', ['README']), 'README (2)');
  const long = 'é'.repeat(125) + '.txt';
  const free = freeName(long, [long]);
  assert.equal(nameProblem(free, [long]), '');
  assert.match(free, / \(2\)\.txt$/);
});
test('clicks pick one, some or a range', () => {
  const all = ['a', 'b', 'c', 'd'];
  const no = { more: false, range: false };
  assert.deepEqual(pickBy(all, ['a', 'b'], 'c', 'a', no), ['c']);
  assert.deepEqual(pickBy(all, ['a', 'b'], 'b', 'a', { more: true, range: false }), ['a']);
  assert.deepEqual(pickBy(all, ['d'], 'a', 'c', { more: false, range: true }), ['a', 'b', 'c']);
  assert.deepEqual(pickBy(all, ['d'], 'b', 'a', { more: true, range: true }), ['d', 'a', 'b']);
  assert.deepEqual(pickBy(all, [], 'b', 'gone', { more: false, range: true }), ['b']);
});
test('types in words', () => {
  assert.equal(typeOf({ name: 'Film.mkv', type: 'file' }), 'MKV video');
  assert.equal(typeOf({ name: 'README', type: 'file' }), 'File');
  assert.equal(typeOf({ name: 'x.y', type: 'folder' }), 'Folder');
});
test('a line of Activity is about one path, not one that starts the same', () => {
  assert.ok(names('Copied /srv/a to /srv/b', '/srv/a'));
  assert.ok(names('Copied /srv/a to /srv/b', '/srv/b'));
  assert.ok(!names('Deleted /srv/ab', '/srv/a'));
  assert.ok(names('Moved /srv/ab to /srv/a', '/srv/a'));
});
