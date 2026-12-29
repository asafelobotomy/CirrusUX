// Who can reach the server and how (the snapshot's access and network
// sections): login accounts, SSH keys, SFTP, FTPS, and its network.

export interface SSHKey {
  type: string;
  fingerprint: string;
  comment?: string;
  /** A FIDO2 security key (sk-…): the SSH form of a passkey. */
  securityKey?: boolean;
  options?: boolean;
  /** Its options hold command=: it runs that command and never gives a shell. */
  forced?: boolean;
  public: string;
}

export interface Account {
  name: string; uid: number; home: string; shell: string;
  canLogin: boolean; admin: boolean; password: boolean;
  locked: boolean; lockedByPanel?: boolean; createdByPanel?: boolean;
  keys: SSHKey[]; totp: boolean; keysError?: string; groups?: string[];
}

export interface SSHInfo {
  installed: boolean; running: boolean; ports: number[];
  passwordAuth: boolean; pubkeyAuth: boolean; kbdInteractive: boolean;
  rootLogin: string; authMethods?: string;
  sftp: boolean; sftpInternal?: boolean;
  allowUsers?: string[]; allowGroups?: string[];
  totp: boolean; keysFile?: string;
  /** Whether sshd writes down what SFTP moves; without it the transfer history has no SFTP lines. */
  sftpLogs?: boolean;
  /** The server's own keys, to compare with what a first connection shows. */
  hostKeys?: SSHKey[];
}

export interface FTPSInfo {
  installed: boolean; running: boolean;
  /** pure-ftpd's TLS level: 3 refuses plain FTP. */
  tls: number;
  user?: string; userSet: boolean; home?: string; passivePorts?: string;
  anonymous: boolean; certSha256?: string;
}

export interface AccessInfo { ssh: SSHInfo; users: Account[]; ftps?: FTPSInfo; errors?: string[] }

export interface NetIface { name: string; kind: string; state: string; mac?: string; mtu: number; mbps?: number; addrs: string[] }

export interface NetworkInfo {
  hostname: string; interfaces: NetIface[];
  gateway?: string; gatewayIface?: string;
  dns: string[]; search?: string[]; tailscale?: string[]; hidden?: number;
}

/** Network settings the panel can change (the snapshot's netEdit section). */
export interface NetEdit {
  resolved: boolean;
  dns: string[]; search: string[];
  tailscale?: { acceptDns: boolean; acceptRoutes: boolean };
  /** A change that undoes itself at the deadline unless it's kept. */
  pending?: { kind: string; what: string; deadline: string };
}

/** The accounts a person logs in with: UID 1000 and up, with a shell. */
export const people = (a: AccessInfo | null): Account[] => (a?.users ?? []).filter((u) => u.uid >= 1000 && u.canLogin);

/** Whether a user may log in over SSH under sshd's AllowUsers and AllowGroups (both must let them in). */
export function sshAllowed(ssh: SSHInfo, u: Account): boolean {
  if (u.locked || !u.canLogin) return false;
  if (u.uid === 0 && ssh.rootLogin === 'no') return false;
  const allow = ssh.allowUsers ?? [];
  const byUser = !allow.length || allow.some((w) => {
    const name = w.split('@')[0];
    return name === '*' || name === u.name;
  });
  const groups = ssh.allowGroups ?? [];
  const byGroup = !groups.length || groups.some((g) => (u.groups ?? []).includes(g));
  return byUser && byGroup;
}

/** The way into each account, in words. */
export function loginMethods(ssh: SSHInfo, u: Account): string[] {
  const out: string[] = [];
  // A key that only runs a set command is no way in.
  const keys = u.keys.filter((k) => !k.forced);
  const sk = keys.filter((k) => k.securityKey).length;
  if (ssh.pubkeyAuth && keys.length) out.push(sk ? `${keys.length} key${keys.length > 1 ? 's' : ''} (${sk} security key${sk > 1 ? 's' : ''})` : `${keys.length} key${keys.length > 1 ? 's' : ''}`);
  if (ssh.passwordAuth && u.password) out.push('password');
  if (ssh.totp && u.totp) out.push('one-time code');
  return out;
}

const KEY_TYPES = ['ssh-ed25519', 'sk-ssh-ed25519@openssh.com', 'ecdsa-sha2-nistp256', 'ecdsa-sha2-nistp384', 'ecdsa-sha2-nistp521', 'sk-ecdsa-sha2-nistp256@openssh.com', 'ssh-rsa'];
const INCOMPLETE = 'This key looks incomplete. Copy the whole line from the .pub file.';

/** The bytes of a key as the server reads them (padded base64), or null. */
function keyBytes(b64: string): Uint8Array | null {
  if (b64.length % 4 || !/^[A-Za-z0-9+/]+={0,2}$/.test(b64)) return null;
  try {
    return Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
  } catch {
    return null;
  }
}

/** Says what is wrong with a pasted public key before it is sent; the server checks it again. */
export function keyProblem(text: string): string | null {
  const f = text.trim().split(/\s+/);
  if (!text.trim()) return 'Paste a public key.';
  if (/PRIVATE KEY/.test(text)) return "That's a private key. Never share it. Paste the .pub file instead.";
  if (!KEY_TYPES.includes(f[0])) return 'A public key starts with ssh-ed25519, sk-ssh-ed25519@openssh.com, ecdsa-sha2-… or ssh-rsa.';
  if (f.slice(1).some((w) => KEY_TYPES.includes(w))) return 'Paste one key at a time.';
  const blob = f.length < 2 ? null : keyBytes(f[1]);
  if (!blob || blob.length < 4) return INCOMPLETE;
  // A key starts with its own type's name, after that name's length.
  const n = new DataView(blob.buffer).getUint32(0);
  if (n > 64 || n + 4 > blob.length || String.fromCharCode(...blob.subarray(4, 4 + n)) !== f[0]) return INCOMPLETE;
  if (f[0] === 'ssh-rsa' && blob.length < 270) return 'This RSA key is under 2048 bits, which is too weak. Make a new one with ssh-keygen -t ed25519.';
  if (f.length > 2 && !/^[A-Za-z0-9@._+:-][A-Za-z0-9@._+: -]{0,99}$/.test(f.slice(2).join(' '))) return 'Comment: letters, digits, spaces and @._+:- only, up to 100.';
  return null;
}

/** Whether an account has a way in, as the server counts it before it locks an admin. */
function hasWayIn(ssh: SSHInfo, u: Account): boolean {
  const known = ssh.installed || ssh.pubkeyAuth || ssh.passwordAuth;
  if (u.password && (!known || ssh.passwordAuth)) return true;
  return (!known || ssh.pubkeyAuth) && u.keys.length > 0;
}

/** Why an account can't be locked: it is the only administrator who can log in. */
export function lockRefusal(a: AccessInfo, u: Account): string | undefined {
  if (!u.admin) return undefined;
  const other = a.users.some((o) => o.name !== u.name && o.uid >= 1000 && o.admin && o.canLogin && !o.locked && hasWayIn(a.ssh, o));
  return other ? undefined : `${u.name} is the only administrator who can log in. Locking it would shut everyone out.`;
}

/** Why a key can't be removed: it is the account's last, and passwords are off. */
export function lastKeyRefusal(ssh: SSHInfo, u: Account): string | undefined {
  return !ssh.passwordAuth && u.keys.length === 1 ? `${u.name}'s last key, and password logins are off. Lock the account instead.` : undefined;
}

/** Whether text is an IPv4 or IPv6 address, as the server will read it. */
export function isIP(s: string): boolean {
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(s)) return s.split('.').every((n) => Number(n) <= 255);
  if (!/^[0-9a-f:.]+$/i.test(s) || !s.includes(':')) return false;
  try {
    new URL(`http://[${s}]/`);
    return true;
  } catch {
    return false;
  }
}

/** What is wrong with a list of DNS servers; null when nothing is. */
export function dnsProblem(servers: string[]): string | null {
  if (servers.length > 3) return 'At most 3 servers.';
  for (const s of servers) {
    if (/^(127\.|0\.0\.0\.0|22[4-9]\.|23\d\.)/.test(s) || /^::1?$/.test(s) || s.includes('%')) return `${s} can't be a DNS server here.`;
    if (!isIP(s)) return `${s} isn't an IP address.`;
  }
  return null;
}

/**
 * What to ask before an account accepts the panel Terminal's own key. It
 * isn't like adding a person's key: the gateway holds this one, so everyone
 * who can use the panel can then log in as the account.
 */
export function terminalKeyAsk(server: string, account: { name: string; admin: boolean }): { title: string; body: string } {
  const { name, admin } = account;
  return {
    title: `Allow Terminal for ${name}?`,
    body:
      `Anyone who can use this panel will be able to open a terminal on ${server} as ${name}, ` +
      `without a password or key.` +
      (admin
        ? ` ${name} is an administrator, so that can lead to root on ${server} (sudo may still ask for a password).`
        : '') +
      ` To undo, remove the key marked "panel terminal".`,
  };
}
