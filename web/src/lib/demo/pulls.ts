// Sample pull requests for demo mode, shaped like the gateway's answers.
import { ApiError } from '../api.svelte';
import { now } from '../time.svelte';
import type { Comparison, Pull, PullDetail } from '../git/pulls';

const ago = (days: number) => new Date(now().getTime() - days * 86_400_000).toISOString();
const sha = (n: number) => n.toString(16).padStart(8, '0').repeat(5);

const header: Comparison = {
  base: sha(11), head: sha(12), mergeBase: sha(11), ahead: 2, behind: 0, truncated: false,
  commits: [
    { sha: sha(12), parents: [sha(13)], author: 'Sam', email: 'sam@example.com', time: ago(3), subject: 'New colours for the header' },
    { sha: sha(13), parents: [sha(11)], author: 'Sam', email: 'sam@example.com', time: ago(4), subject: 'Header: one row on phones' },
  ],
  files: [
    {
      path: 'css/site.css', change: 'modified', added: 3, removed: 2, binary: false,
      patch: 'diff --git a/css/site.css b/css/site.css\n--- a/css/site.css\n+++ b/css/site.css\n@@ -4,6 +4,7 @@ header {\n   display: flex;\n-  background: #204060;\n-  color: white;\n+  flex-wrap: nowrap;\n+  background: #1b2a4a;\n+  color: #f4f1ea;\n   padding: 12px 20px;\n }\n',
    },
    {
      path: 'img/logo-small.svg', change: 'added', added: 4, removed: 0, binary: false,
      patch: 'diff --git a/img/logo-small.svg b/img/logo-small.svg\nnew file mode 100644\n--- /dev/null\n+++ b/img/logo-small.svg\n@@ -0,0 +1,4 @@\n+<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">\n+  <title>Home</title>\n+  <circle cx="12" cy="12" r="9" fill="#f4f1ea"/>\n+</svg>\n',
    },
  ],
};

const gallery: Comparison = {
  base: sha(9), head: sha(10), mergeBase: sha(9), ahead: 1, behind: 0, truncated: false,
  commits: [{ sha: sha(10), parents: [sha(9)], author: 'Sam', email: 'sam@example.com', time: ago(41), subject: 'Gallery: load photos as you scroll' }],
  files: [
    {
      path: 'gallery.html', change: 'modified', added: 1, removed: 1, binary: false,
      patch: 'diff --git a/gallery.html b/gallery.html\n--- a/gallery.html\n+++ b/gallery.html\n@@ -12,3 +12,3 @@\n <main>\n-  <img src="photos/1.jpg">\n+  <img src="photos/1.jpg" loading="lazy">\n </main>\n',
    },
  ],
};

const pulls: Record<string, PullDetail[]> = {
  website: [
    {
      number: 2, title: 'Redesign the header', base: 'main', head: 'redesign', state: 'open', author: 'you',
      body: 'The header wrapped onto two rows on phones.\n\n- One row at every width\n- Darker blue, so the menu reads better\n- A small logo for narrow screens\n\nLooked at on a phone and on the desktop.',
      opened: ago(4), updated: ago(3), baseSha: sha(11), headSha: sha(12), changes: header, merge: { clean: true, forward: true, clashes: [] },
      events: [
        { at: ago(4), who: 'you', kind: 'opened', text: 'Opened, to bring redesign into main' },
        { at: ago(3), who: 'you', kind: 'pushed', text: '1 commit added' },
      ],
    },
    {
      number: 1, title: 'Gallery: load photos as you scroll', base: 'main', head: 'lazy-photos', state: 'merged', author: 'you',
      body: 'The gallery page fetched every photo at once.', opened: ago(42), updated: ago(40), closed: ago(40),
      baseSha: sha(9), headSha: sha(10), mergedSha: sha(10), changes: gallery,
      events: [
        { at: ago(42), who: 'you', kind: 'opened', text: 'Opened, to bring lazy-photos into main' },
        { at: ago(40), who: 'you', kind: 'merged', text: 'Merged: main now holds these commits' },
      ],
    },
  ],
};

export const listPulls = async (name: string): Promise<Pull[]> => (pulls[name] ?? []).map(({ changes: _c, events: _e, ...p }) => p);

export async function getPull(name: string, n: number): Promise<PullDetail> {
  const p = (pulls[name] ?? []).find((x) => x.number === n);
  if (!p) throw new ApiError(404, `There's no pull request ${n} in ${name} (CG-701)`);
  return p;
}

export async function compare(name: string, base: string, head: string): Promise<Comparison> {
  if (name === 'website' && base === 'main' && head === 'redesign') return header;
  return { base: sha(1), head: sha(1), mergeBase: sha(1), ahead: 0, behind: 0, commits: [], files: [], truncated: false };
}
