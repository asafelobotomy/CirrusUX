// A year of sample commits for demo mode, the same every time.
import { now } from '../time.svelte';
import { addDays, dayIn, type Days, type GitActivity, type RecentCommit } from '../git/people';

const sha = (n: number) => n.toString(16).padStart(8, '0').repeat(5);
let me = { name: 'Alex', emails: ['alex@example.com', 'alex@laptop.example'] };

function sample(): { days: Days; weeks: Record<string, number[]> } {
  const days: Days = {};
  const weeks: Record<string, number[]> = { website: Array(12).fill(0), notes: Array(12).fill(0) };
  const today = dayIn(now(), 'UTC');
  let seed = 7;
  const rand = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  for (let i = 0; i < 420; i++) {
    const day = addDays(today, -i);
    const quiet = day >= '2026-04-06' && day < '2026-04-27';
    const thu = new Date(day + 'T00:00:00Z').getUTCDay() === 4;
    const n = quiet || (i > 8 && rand() < (thu ? 0.25 : 0.52)) ? 0 : 1 + Math.floor(rand() * (thu ? 5 : 3));
    if (!n) continue;
    const mine = rand() < 0.75 || i < 9 ? n : 0;
    days[day] = [n, mine];
    if (i < 84) weeks[rand() < 0.6 ? 'website' : 'notes'][11 - Math.floor(i / 7)] += n;
  }
  return { days, weeks };
}

export async function getActivity(): Promise<GitActivity> {
  const { days, weeks } = sample();
  const all = Object.values(days).reduce((a, d) => a + d[0], 0);
  const mine = Object.values(days).reduce((a, d) => a + d[1], 0);
  const c = (daysAgo: number, repo: string, ref: string, n: number, subject: string, author = 'Alex'): RecentCommit => ({
    repo, ref, sha: sha(n), parents: [], author, email: `${author.toLowerCase()}@example.com`, subject, time: new Date(now().getTime() - daysAgo * 86_400_000).toISOString(),
  });
  const recent = [
    c(1, 'notes', 'main', 3, 'Add the packing list', 'Sam'), c(3, 'website', 'redesign', 12, 'New colours for the header'),
    c(6, 'notes', 'main', 2, 'Recipes: fix the bread timings', 'Sam'), c(9, 'website', 'main', 11, 'Update the photo gallery'), c(21, 'website', 'main', 10, 'Say how to preview the site'),
  ];
  const share = (n: number) => [Math.round(n * 0.62), n - Math.round(n * 0.62)];
  return {
    me, days,
    repos: [
      { name: 'website', all: share(all)[0], mine: share(mine)[0], weeks: weeks.website },
      { name: 'notes', all: share(all)[1], mine: share(mine)[1], weeks: weeks.notes },
      { name: 'empty-project', all: 0, mine: 0, weeks: Array(12).fill(0) },
    ],
    emails: [
      { email: 'alex@example.com', name: 'Alex', commits: mine - 72, last: recent[1].time, mine: me.emails.includes('alex@example.com') },
      { email: 'alex@laptop.example', name: 'alex', commits: 72, last: recent[4].time, mine: me.emails.includes('alex@laptop.example') },
      { email: 'sam@example.com', name: 'Sam', commits: all - mine, last: recent[0].time, mine: me.emails.includes('sam@example.com') },
    ],
    recent, recentMine: recent.filter((r) => me.emails.includes(r.email)), first: '2025-09-08T10:00:00Z',
  };
}

export async function putMe(p: { name: string; emails: string[] }): Promise<void> {
  me = p;
}
