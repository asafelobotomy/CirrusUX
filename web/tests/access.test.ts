import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dnsProblem, isIP, keyProblem, lastKeyRefusal, lockRefusal, loginMethods, people, sshAllowed, terminalKeyAsk, type Account, type SSHInfo } from '../src/lib/access.ts';

const ssh: SSHInfo = { installed: true, running: true, ports: [22], passwordAuth: false, pubkeyAuth: true, kbdInteractive: true, rootLogin: 'prohibit-password', sftp: true, totp: true };
const user = (o: Partial<Account>): Account => ({ name: 'alice', uid: 1000, home: '/home/alice', shell: '/bin/bash', canLogin: true, admin: false, password: true, locked: false, keys: [], totp: false, ...o });
const key = (sk = false) => ({ type: sk ? 'sk-ssh-ed25519@openssh.com' : 'ssh-ed25519', fingerprint: 'SHA256:x', public: 'x', securityKey: sk });

/** A public key line of the given type whose body is n bytes of nothing. */
function pub(type: string, n: number, comment = ''): string {
  const head = Buffer.alloc(4);
  head.writeUInt32BE(type.length);
  return `${type} ${Buffer.concat([head, Buffer.from(type), Buffer.alloc(n)]).toString('base64')}${comment && ' ' + comment}`;
}
const ed = pub('ssh-ed25519', 36, 'alice@laptop');

test('a pasted key is checked before it is sent', () => {
  assert.equal(keyProblem(ed), null);
  assert.equal(keyProblem(pub('ssh-rsa', 268)), null);
  assert.match(keyProblem('-----BEGIN OPENSSH PRIVATE KEY-----') ?? '', /private key/);
  assert.match(keyProblem('ssh-dss AAAA') ?? '', /starts with/);
  assert.match(keyProblem(`command="date" ${ed}`) ?? '', /starts with/);
  assert.match(keyProblem(pub('ssh-ed25519', 36, 'x"; rm -rf /')) ?? '', /Comment/);
  assert.match(keyProblem('') ?? '', /Paste/);
});

test('what the server would refuse in a key is said in the form', () => {
  assert.match(keyProblem(`${ed}\n${pub('ssh-ed25519', 36, 'bob@desk')}`) ?? '', /one key at a time/);
  assert.match(keyProblem(`${ed} ${ed}`) ?? '', /one key at a time/);
  assert.match(keyProblem(pub('ssh-rsa', 140)) ?? '', /under 2048 bits/);
  // Cut short: not whole base64, or not the type it says it is.
  assert.match(keyProblem(`ssh-ed25519 ${ed.split(' ')[1].slice(0, 30)}`) ?? '', /incomplete/);
  assert.match(keyProblem('ssh-ed25519 AAAA') ?? '', /incomplete/);
  assert.match(keyProblem(`ssh-rsa ${ed.split(' ')[1]}`) ?? '', /incomplete/);
  assert.match(keyProblem('ssh-ed25519') ?? '', /incomplete/);
});

test('the only administrator who can log in is not offered for locking', () => {
  const admin = user({ admin: true, password: false, keys: [key()] });
  const info = (...users: Account[]) => ({ ssh, users });
  assert.match(lockRefusal(info(admin, user({ name: 'bob', uid: 1001 })), admin) ?? '', /only administrator/);
  assert.equal(lockRefusal(info(admin, user({ name: 'bob', uid: 1001 })), user({ name: 'bob', uid: 1001 })), undefined);
  const second = (o: Partial<Account>) => user({ name: 'carol', uid: 1002, admin: true, password: false, keys: [key()], ...o });
  assert.equal(lockRefusal(info(admin, second({})), admin), undefined);
  // An admin who is locked, or has only a password sshd won't take, is no way back in.
  assert.ok(lockRefusal(info(admin, second({ locked: true })), admin));
  assert.ok(lockRefusal(info(admin, second({ keys: [], password: true })), admin));
  assert.ok(lockRefusal(info(admin, user({ name: 'root', uid: 0, admin: true, keys: [key()] })), admin));
});

test('a last key stays while password logins are off', () => {
  assert.match(lastKeyRefusal(ssh, user({ keys: [key()] })) ?? '', /last key/);
  assert.equal(lastKeyRefusal(ssh, user({ keys: [key(), key(true)] })), undefined);
  assert.equal(lastKeyRefusal({ ...ssh, passwordAuth: true }, user({ keys: [key()] })), undefined);
});

test('AllowUsers and locks decide who may use SSH', () => {
  assert.equal(sshAllowed(ssh, user({})), true);
  assert.equal(sshAllowed({ ...ssh, allowUsers: ['bob@192.0.2.0/24'] }, user({})), false);
  assert.equal(sshAllowed({ ...ssh, allowUsers: ['alice@192.0.2.0/24'] }, user({})), true);
  assert.equal(sshAllowed(ssh, user({ locked: true })), false);
  assert.equal(sshAllowed({ ...ssh, rootLogin: 'no' }, user({ uid: 0, name: 'root' })), false);
});

test('AllowGroups needs the account to be in one of the groups', () => {
  const g = { ...ssh, allowGroups: ['ssh-users'] };
  assert.equal(sshAllowed(g, user({ groups: ['alice', 'ssh-users'] })), true);
  assert.equal(sshAllowed(g, user({ groups: ['alice'] })), false);
  assert.equal(sshAllowed({ ...g, allowUsers: ['bob@192.0.2.0/24'] }, user({ groups: ['ssh-users'] })), false);
});

test('login methods follow what sshd allows', () => {
  assert.deepEqual(loginMethods(ssh, user({ keys: [key(), key(true)], totp: true })), ['2 keys (1 security key)', 'one-time code']);
  assert.deepEqual(loginMethods({ ...ssh, passwordAuth: true }, user({})), ['password']);
  assert.deepEqual(loginMethods(ssh, user({})), []);
  // A key that only runs a set command, as cloud images put on root, is no login.
  assert.deepEqual(loginMethods(ssh, user({ keys: [{ ...key(), options: true, forced: true }] })), []);
});

test('people are login accounts from UID 1000', () => {
  const a = { ssh, users: [user({ name: 'root', uid: 0 }), user({}), user({ name: 'media', uid: 1001, canLogin: false })] };
  assert.deepEqual(people(a).map((u) => u.name), ['alice']);
  assert.deepEqual(people(null), []);
});

test("the Terminal's key gets its own question", () => {
  const plain = terminalKeyAsk('homeserver', { name: 'alice', admin: false });
  assert.match(plain.title, /Allow Terminal for alice/);
  assert.match(plain.body, /Anyone who can use this panel/);
  assert.doesNotMatch(plain.body, /root/);
  const admin = terminalKeyAsk('homeserver', { name: 'bob', admin: true });
  assert.match(admin.body, /bob is an administrator/);
  assert.match(admin.body, /root on homeserver/);
});

test('a DNS server must be a real address before the dialog opens', () => {
  for (const ok of ['192.0.2.53', '9.9.9.9', '2001:db8::53', 'fd00::1', '::ffff:192.0.2.1']) assert.equal(isIP(ok), true, ok);
  for (const bad of ['999.1.1.1', '1.2.3', '1.2.3.4.5', '192.0.2.256', 'dns.example', '12345', 'abcd', '2001:db8:::1', '1:2', 'fe80::1%eth0', '']) assert.equal(isIP(bad), false, bad);
  assert.equal(dnsProblem(['192.0.2.53', '2001:db8::53']), null);
  assert.equal(dnsProblem([]), null);
  assert.match(dnsProblem(['999.1.1.1']) ?? '', /999\.1\.1\.1 isn't an IP address/);
  assert.match(dnsProblem(['127.0.0.53']) ?? '', /can't be a DNS server/);
  assert.match(dnsProblem(['192.0.2.1', '192.0.2.2', '192.0.2.3', '192.0.2.4']) ?? '', /At most 3/);
});
