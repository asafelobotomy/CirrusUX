// How an action is named while it is on its way, or when it failed.
// No imports, so the unit tests run it directly.

// An action's label says what was done ("Created repository notes"),
// because the same words go into Activity. Before it is done, or when it
// failed, that reads as if it happened: these turn the first word round.
const DOING: Record<string, string> = {
  Added: 'Adding', Allowed: 'Allowing', Changed: 'Changing', Checked: 'Checking', Chose: 'Choosing', Created: 'Creating',
  Deleted: 'Deleting', Imported: 'Importing', Kept: 'Keeping', Locked: 'Locking', Made: 'Making', Measured: 'Measuring',
  Merged: 'Merging', Moved: 'Moving', Put: 'Putting', Rebased: 'Rebasing', Released: 'Releasing', Removed: 'Removing',
  Renamed: 'Renaming', Restored: 'Restoring', Revoked: 'Revoking', Set: 'Setting', Stopped: 'Stopping', Submitted: 'Submitting',
  Took: 'Taking', Undid: 'Undoing', Unlocked: 'Unlocking', Went: 'Going', Woke: 'Waking',
};

/** The label as something still under way: "Created repository notes" gives "Creating repository notes". '' when it can't tell. */
export function doing(label: string): string {
  const [first, ...rest] = label.split(' ');
  // "Started installing Notes" is already about something under way.
  if (first === 'Started' && /^[a-z]+ing$/.test(rest[0] ?? '')) return [rest[0][0].toUpperCase() + rest[0].slice(1), ...rest.slice(1)].join(' ');
  if (/^[A-Z][a-z]+ing$/.test(first)) return label;
  return DOING[first] ? [DOING[first], ...rest].join(' ') : '';
}

/** What to say when an action failed, without making it sound done. */
export function failedText(label: string, error: string): string {
  const d = doing(label);
  return d ? `${d} failed: ${error}` : `Not done: ${label}. ${error}`;
}
