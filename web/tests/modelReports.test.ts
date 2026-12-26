import { test } from 'node:test';
import assert from 'node:assert/strict';
import { reportLine } from '../src/lib/modelReports.ts';

const base = { at: '2026-12-26T21:40:02.123456Z', last: '2026-12-26T21:40:02.123456Z', via: 'app' as const, from: 'Desk', summary: 'It said there was no disk', times: 1 };

test('a report is one line, with what it leaves out left out', () => {
  assert.equal(reportLine(base), '2026-12-26T21:40:02Z [WRN] Desk, connected app: It said there was no disk');
  assert.equal(
    reportLine({ ...base, via: 'chat', from: 'small (Near)', about: 'disk_usage', details: 'Asked twice', times: 3, last: '2026-12-26T22:00:00Z' }),
    '2026-12-26T21:40:02Z [WRN] small (Near), chat: disk_usage: It said there was no disk | Asked twice [reported 3 times, last 2026-12-26T22:00:00Z]',
  );
});
