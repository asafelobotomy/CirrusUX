import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fmtBytes, fmtCost, readEvents, takeEvents } from '../src/lib/chat/stream.ts';
import { sameModel } from '../src/lib/chat/types.ts';

test('events come off the front of what has arrived, whole ones only', () => {
  const a = takeEvents('event: text\ndata: {"text":"Hel"}\n\nevent: text\ndata: {"te');
  assert.deepEqual(a.events, [{ event: 'text', data: { text: 'Hel' } }]);
  assert.equal(a.rest, 'event: text\ndata: {"te');
  const b = takeEvents(a.rest + 'xt":"lo"}\n\n');
  assert.deepEqual(b.events, [{ event: 'text', data: { text: 'lo' } }]);
  assert.equal(b.rest, '');
});

test('a piece that is not JSON, or has no data, is passed over', () => {
  const { events } = takeEvents(': keep-alive\n\nevent: text\ndata: <html>\n\nevent: done\r\ndata: {"ok":true}\r\n\r\n');
  assert.deepEqual(events, [{ event: 'done', data: { ok: true } }]);
});

test('a response is read to its end, across pieces that split an event and a character', async () => {
  const bytes = new TextEncoder().encode('event: text\ndata: {"text":"caf\u00e9 "}\n\nevent: done\ndata: {}');
  const cut = bytes.indexOf(0xc3) + 1; // in the middle of é
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(bytes.slice(0, cut));
      c.enqueue(bytes.slice(cut));
      c.close();
    },
  });
  const seen: string[] = [];
  await readEvents({ body }, (e) => seen.push(`${e.event}:${(e.data as { text?: string }).text ?? ''}`));
  assert.deepEqual(seen, ['text:café ', 'done:']);
});

test('sizes and costs read as a person says them', () => {
  assert.equal(fmtBytes(5.2e9), '5.2 GB');
  assert.equal(fmtBytes(47e9), '47 GB');
  assert.equal(fmtBytes(3.3e8), '330 MB');
  assert.equal(fmtCost(4200, 1380), '4.2 s · 1,380 tokens');
  assert.equal(fmtCost(61_000), '61 s');
  assert.equal(fmtCost(), '');
});

test('a model is the same one only on the same connection', () => {
  assert.ok(sameModel({ conn: 'a', model: 'm' }, { conn: 'a', model: 'm' }));
  assert.ok(!sameModel({ conn: 'a', model: 'm' }, { conn: 'b', model: 'm' }));
  assert.ok(!sameModel(null, { conn: 'a', model: 'm' }));
});
