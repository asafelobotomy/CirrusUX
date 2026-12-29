// What the Terminal page can say before and after a connection: whether an
// account takes the panel's key, why sshd turned it away, and which host
// keys the server itself reports.
import type { Account, SSHKey } from '../access';

/** Whether the account has the panel's key among its SSH keys. */
export function hasPanelKey(account: Pick<Account, 'keys'> | undefined, panelKey: string): boolean {
  const pub = panelKey.trim().split(/\s+/).slice(0, 2).join(' ');
  return !!pub && !!account?.keys.some((k) => k.public === pub);
}

/** True when a session's last words were sshd refusing every key offered. */
export function keyRefused(output: string): boolean {
  const last = output.trimEnd().split('\n').slice(-6).join('\n');
  return /Permission denied \([^)\n]*publickey[^)\n]*\)/.test(last);
}

const NAMES: [RegExp, string][] = [[/^ssh-ed25519/, 'ED25519'], [/^ecdsa-/, 'ECDSA'], [/^(ssh-rsa|rsa-)/, 'RSA']];

/** Host keys as ssh's first-connection question names them: "ED25519 SHA256:…". */
export function hostKeyLines(keys: Pick<SSHKey, 'type' | 'fingerprint'>[] | undefined): string[] {
  return (keys ?? []).map((k) => `${NAMES.find(([re]) => re.test(k.type))?.[1] ?? k.type} ${k.fingerprint}`);
}
