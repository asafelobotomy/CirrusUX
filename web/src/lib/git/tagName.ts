// Tag names. No imports, so the unit tests run them directly.

/** The gateway's rule for a branch's or tag's name (githost.validBranch). */
export function validRefName(name: string): boolean {
  return name !== '' && name.length <= 255 && !/^[-/]|\.\.|\/\/|@\{|[/.]$|\.lock$|[ ~^:?*[\\\x00-\x1f\x7f]/.test(name);
}

/** Whether a tag names a version before a release, such as v1.2.0-rc.1. */
export const isPrerelease = (tag: string): boolean => /^v?\d+(\.\d+)+-/.test(tag);

/** The version after the highest one tagged, its last number one up: v1.4.0 gives v1.4.1. Empty with none. */
export function nextTag(tags: string[]): string {
  const found = tags.map((t) => /^(v?)(\d+)\.(\d+)(?:\.(\d+))?$/.exec(t)).filter((m) => m !== null);
  found.sort((a, b) => +b[2] - +a[2] || +b[3] - +a[3] || +(b[4] ?? 0) - +(a[4] ?? 0));
  const m = found[0];
  if (!m) return '';
  return m[4] === undefined ? `${m[1]}${m[2]}.${+m[3] + 1}` : `${m[1]}${m[2]}.${m[3]}.${+m[4] + 1}`;
}
