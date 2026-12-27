// Sample releases for demo mode, shaped like the gateway's answers.
import { now } from '../time.svelte';
import type { Release } from '../git/releases';

const ago = (days: number) => new Date(now().getTime() - days * 86_400_000).toISOString();
const sha = (n: number) => n.toString(16).padStart(8, '0').repeat(5);

export const listReleases = async (repo: string): Promise<Release[]> => repo !== 'website' ? [] : [
  {
    id: 'd000000000000002', tag: 'v1.1.0-rc.1', target: sha(12), title: 'Website 1.1, to try', draft: true, prerelease: true, who: 'you', created: ago(2),
    notes: 'Changes since v1.0:\n\n- New colours for the header (0000000c)\n- Bigger buttons on phones (00000016)\n', notesWritten: true, files: [], github: { want: false },
  },
  {
    id: 'd000000000000001', tag: 'v1.0', commit: sha(10), title: 'Website 1.0', draft: false, prerelease: false, who: 'you', created: ago(40), published: ago(40), latest: true,
    notes: 'The first version for everyone.\n\n- A gallery with every photo\n- Works on phones\n', build: 'c00000000000000a',
    files: [
      { id: 'f1', name: 'website-1.0.zip', size: 45_100_000, sha256: sha(77).repeat(2).slice(0, 64), added: ago(40), who: 'Builds' },
      { id: 'f2', name: 'cirrus-build-release.json', size: 612, sha256: sha(78).repeat(2).slice(0, 64), added: ago(40), who: 'Builds' },
      { id: 'f3', name: 'cirrus-build-release.json.sig', size: 310, sha256: sha(79).repeat(2).slice(0, 64), added: ago(40), who: 'Builds' },
    ],
    aur: [{ name: 'website-tools', version: '1.0-1' }],
    github: { want: true, url: 'https://github.com/example/website/releases/tag/v1.0', at: ago(40) },
  },
];

export const writtenNotes = async (): Promise<{ notes: string }> => ({ notes: 'Changes since v1.0:\n\n- New colours for the header (0000000c)\n' });
