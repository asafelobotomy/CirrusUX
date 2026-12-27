// The public half of an age key, worked out in the browser, so the owner can
// check that they still have the right key without sending it anywhere.

const CHARS = 'qpzry9x8gf2tvdw0s3jn54khce6mua7l';

function polymod(values: number[]): number {
  let c = 1;
  for (const v of values) {
    const top = c >>> 25;
    c = ((c & 0x1ffffff) << 5) ^ v;
    [0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3].forEach((g, i) => { if ((top >>> i) & 1) c ^= g; });
  }
  return c >>> 0;
}

const expand = (hrp: string): number[] => [...[...hrp].map((c) => c.charCodeAt(0) >> 5), 0, ...[...hrp].map((c) => c.charCodeAt(0) & 31)];

function regroup(data: number[], from: number, to: number): number[] {
  const out: number[] = [];
  let acc = 0, bits = 0;
  for (const v of data) {
    acc = ((acc << from) | v) & 0xfff;
    bits += from;
    while (bits >= to) { bits -= to; out.push((acc >> bits) & ((1 << to) - 1)); }
  }
  if (to === 5 && bits) out.push((acc << (5 - bits)) & 31);
  return out;
}

/** The bytes of a Bech32 text with this start, null if it was mistyped. */
export function unbech32(text: string, hrp: string): Uint8Array | null {
  const t = text.toLowerCase();
  if (!t.startsWith(`${hrp}1`)) return null;
  const data = [...t.slice(hrp.length + 1)].map((c) => CHARS.indexOf(c));
  if (data.length < 7 || data.includes(-1) || polymod([...expand(hrp), ...data]) !== 1) return null;
  return Uint8Array.from(regroup(data.slice(0, -6), 5, 8));
}

export function bech32(bytes: Uint8Array, hrp: string): string {
  const data = regroup([...bytes], 8, 5);
  const sum = polymod([...expand(hrp), ...data, 0, 0, 0, 0, 0, 0]) ^ 1;
  return `${hrp}1${[...data, ...[0, 1, 2, 3, 4, 5].map((i) => (sum >>> (5 * (5 - i))) & 31)].map((v) => CHARS[v]).join('')}`;
}

/** The secret key in a paste: the key itself or its whole file. */
export const findKey = (pasted: string): string => /(?:^|\s)(AGE-SECRET-KEY-1[A-Z0-9]{40,})(?=\s|$)/.exec(pasted)?.[1] ?? '';

export type KeyCheck = 'right' | 'other' | 'broken' | 'cannot';

/** Whether the pasted key opens what is locked to one of these public keys. */
export async function checkKey(pasted: string, publicKeys: string[]): Promise<KeyCheck> {
  const secret = unbech32(findKey(pasted), 'age-secret-key-');
  if (secret?.length !== 32) return 'broken';
  try {
    // PKCS #8 around the 32 bytes; the exported JWK carries the public half.
    const der = new Uint8Array([0x30, 0x2e, 2, 1, 0, 0x30, 5, 6, 3, 0x2b, 0x65, 0x6e, 4, 0x22, 4, 0x20, ...secret]);
    const key = await crypto.subtle.importKey('pkcs8', der, { name: 'X25519' }, true, ['deriveBits']);
    const { x } = await crypto.subtle.exportKey('jwk', key);
    const pub = Uint8Array.from(atob(x!.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0));
    return publicKeys.includes(bech32(pub, 'age')) ? 'right' : 'other';
  } catch {
    return 'cannot'; // an older browser, or a page not on https
  }
}
