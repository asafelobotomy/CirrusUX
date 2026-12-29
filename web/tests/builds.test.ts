import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { failedStep, startsWords, type BuildRun, type Pipeline } from '../src/lib/git/builds.ts';

const step = (name: string, state: BuildRun['steps'][number]['state']) => ({ name, image: 'alpine:3', state });

test('the step that failed a build is the one its reason names', () => {
  // soft was allowed to fail; hard failed the build.
  const steps = [step('soft', 'failed'), step('hard', 'failed'), step('later', 'skipped')];
  assert.equal(failedStep({ state: 'failed', steps, error: 'Step hard failed (exit code 1)' }), 1);
  assert.equal(failedStep({ state: 'failed', steps, error: "Step hard: couldn't pull alpine:3" }), 1);
  assert.equal(failedStep({ state: 'failed', steps, error: 'Step soft failed (exit code 3)' }), 0);
  // No reason that names a step: the last one that failed ended the build.
  assert.equal(failedStep({ state: 'failed', steps, error: 'The server stopped reporting on it' }), 1);
  assert.equal(failedStep({ state: 'failed', steps }), 1);
  // A build that passed shows the step it let fail.
  assert.equal(failedStep({ state: 'passed', steps: [step('soft', 'failed'), step('ok', 'passed')] }), 0);
  assert.equal(failedStep({ state: 'passed', steps: [step('ok', 'passed')] }), -1);
  assert.equal(failedStep({ state: 'failed', steps: [], error: 'x' }), -1);
});

test('a pipeline says what starts it as a push really does', () => {
  const on = { onPush: true, wake: false };
  const p = (name: string, more: Partial<Pipeline> = {}): Pipeline => ({ repo: 'demo', branch: 'main', name, steps: ['test'], settings: on, ...more });
  assert.deepEqual(startsWords(p('build')), ['On every push, once the server is awake']);
  assert.deepEqual(startsWords(p('build', { branches: ['main'] })), ['On every push to main, once the server is awake']);
  // Another pipeline builds a branch only when it lists it.
  assert.deepEqual(startsWords(p('slow')), ['By hand']);
  assert.deepEqual(startsWords(p('slow', { branches: ['sec/*'] })), ['On every push to sec/*, once the server is awake']);
  assert.deepEqual(startsWords(p('release', { tags: ['v*'] })), ['When a v* tag is pushed, once the server is awake']);
  // build.yml builds every branch whether or not it lists tags too.
  assert.deepEqual(startsWords(p('build', { tags: ['v*'] })), ['On every push, once the server is awake', 'When a v* tag is pushed, once the server is awake']);
  assert.deepEqual(startsWords(p('build', { settings: { onPush: false, wake: false } })), ['By hand']);
});

// A button in a form submits it unless it says type="button": Bring in…
// under Copy elsewhere opened the Save question that way.
test('every button in a form of the Git pages says its type', () => {
  const dir = new URL('../src/lib/git/', import.meta.url);
  for (const f of readdirSync(dir).filter((n) => n.endsWith('.svelte'))) {
    const src = readFileSync(new URL(f, dir), 'utf8');
    for (const form of src.match(/<form\b[\s\S]*?<\/form>/g) ?? []) {
      for (const tag of form.match(/<(?:Button|button)\b(?:[^>{]|\{(?:[^{}]|\{[^{}]*\})*\})*>/g) ?? []) {
        assert.match(tag, /\stype="(button|submit)"/, `${f}: ${tag.slice(0, 90)}`);
      }
    }
  }
});
