// How the Storage page names what was measured (internal/storage).

/** Where the file manager keeps deleted files, inside each folder it may change (internal/files). */
const DELETED = '.cirrusux-deleted';

/** A sub-folder's name as the panel says it. */
export const childName = (name: string): string => (name === DELETED ? 'Deleted files' : name);
export const isDeleted = (name: string): boolean => name === DELETED;

/**
 * For each folder, the label of an earlier folder on the same disk. Such a
 * folder shows its own size: the disk's free space is said once, so four
 * folders on one disk don't read as four disks.
 */
export function sameDiskAs(roots: { label: string; diskSize: number; diskFree: number }[]): (string | undefined)[] {
  const first = new Map<string, string>();
  return roots.map((r) => {
    if (!r.diskSize) return undefined;
    const key = `${r.diskSize}/${r.diskFree}`; // folders on one disk share both
    const was = first.get(key);
    if (was === undefined) first.set(key, r.label);
    return was;
  });
}
