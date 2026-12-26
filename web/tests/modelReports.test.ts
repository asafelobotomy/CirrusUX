import { test } from 'node:test';
import assert from 'node:assert/strict';
import { useLine, reportLine } from '../src/lib/modelReports.ts';

const base = { at: '2026-12-26T21:40:02.123456Z', last: '2026-12-26T21:40:02.123456Z', via: 'app' as const, from: 'Desk', summary: 'It said there was no disk', times: 1 };

test('a report is one line, with what it leaves out left out', () => {
  assert.equal(reportLine(base), '2026-12-26T21:40:02Z [WRN] Desk, connected app: It said there was no disk');
  assert.equal(
    reportLine({ ...base, via: 'chat', from: 'small (Near)', about: 'disk_usage', details: 'Asked twice', times: 3, last: '2026-12-26T22:00:00Z' }),
    '2026-12-26T21:40:02Z [WRN] small (Near), chat: disk_usage: It said there was no disk | Asked twice [reported 3 times, last 2026-12-26T22:00:00Z]',
  );
});

test('a question to a model is one line, and says when it failed', () => {
  const u = { at: '2026-11-01T20:36:02Z', via: 'ask', model: 'small', conn: 'Lab', local: true, tokensIn: 12, tokensOut: 3, ms: 1540, tools: ['containers', 'containers'] };
  assert.equal(useLine(u), '2026-11-01T20:36:02Z [INF] small (Lab, your own hardware) · Ask panel · 12 tokens in, 3 out · 1.5 s · looked at containers');
  assert.match(useLine({ ...u, tokensIn: 0, tokensOut: 0, tools: undefined, error: 'no answer' }), /\[WRN\].*tokens not given.*failed: no answer$/);
});
