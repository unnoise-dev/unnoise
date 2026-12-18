import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, readdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const moduleUrl = new URL('../index.js', import.meta.url).href;
const root = fileURLToPath(new URL('../../../', import.meta.url));
const valid = { suite: 'tickets', caseId: 'refund-01', scorer: 'correctness', score: 1 };

function run(t, code, enabled = true, runId = '') {
  const dir = mkdtempSync(join(tmpdir(), 'unnoise-emit-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const child = spawnSync(process.execPath, ['--input-type=module', '-e',
    `import { record } from ${JSON.stringify(moduleUrl)}; ${code}`], {
    encoding: 'utf8', env: { ...process.env, UNNOISE_OUT: enabled ? dir : '', UNNOISE_RUN_ID: runId },
  });
  const files = readdirSync(dir);
  return { child, dir, files, records: files.flatMap(f => readFileSync(join(dir, f), 'utf8').trim().split('\n').map(JSON.parse)) };
}

test('unset output is a no-op, including validation', t => {
  const { child, files } = run(t, 'record(null);', false);
  assert.equal(child.status, 0, child.stderr);
  assert.deepEqual(files, []);
});

test('appends with defaults and maps fields; CLI accepts the directory', t => {
  const first = { ...valid, trial: 2, outputId: 'output', pass: true, tags: ['category:refunds'], costUsd: 0.01,
    latencyMs: 12, tokens: 42, model: 'model', configHash: 'cfg', commit: 'abc' };
  const { child, dir, files, records } = run(t,
    `record(${JSON.stringify(first)}); record({ ...${JSON.stringify(valid)}, caseId: 'second', score: 0 });`, true, 'base');
  assert.equal(child.status, 0, child.stderr);
  assert.equal(files.length, 1);
  assert.match(files[0], /-\d+\.jsonl$/);
  assert.deepEqual(records[0], { schema: 'unnoise/v1', run_id: 'base', suite: 'tickets', case_id: 'refund-01',
    scorer: 'correctness', trial: 2, output_id: 'output', pass: true, tags: ['category:refunds'], cost_usd: 0.01,
    latency_ms: 12, tokens: 42, model: 'model', config_hash: 'cfg', commit: 'abc', score: 1 });
  assert.equal(records[1].score, 0);
  assert.equal(records[1].output_id, 'second/0');
  const cli = spawnSync('go', ['run', '-buildvcs=false', './cmd/unnoise', 'ingest', dir], {
    cwd: root, encoding: 'utf8', env: { ...process.env, GOCACHE: resolve(root, '.cache/go-build') },
  });
  assert.equal(cli.status, 0, cli.stderr);
  assert.equal(cli.stdout.trim().split('\n').length, 2);
});

test('default run, pass-only, and errors omit score', t => {
  const { child, records } = run(t,
    `record({ suite: 's', caseId: 'pass', scorer: 'p', pass: false });
     record({ suite: 's', caseId: 'error', scorer: 'p', error: 'crashed', score: NaN });`);
  assert.equal(child.status, 0, child.stderr);
  assert.equal(records[0].run_id, 'js');
  assert.equal(records[0].score, 0);
  assert.equal(records[1].error, 'crashed');
  assert.ok(!('score' in records[1]));
});

test('invalid records throw before creating output', async t => {
  for (const [field, expression] of [
    ['score', '2'], ['score', '-1'], ['score', 'NaN'], ['score', 'Infinity'], ['score', 'undefined'], ['score', 'null'],
    ['scorer', "''"], ['suite', "''"], ['caseId', "''"], ['trial', '-1'], ['trial', '0.5'],
    ['trial', 'null'], ['costUsd', 'Infinity'], ['tokens', 'NaN'], ['latencyMs', 'null'], ['pass', '1'], ['tags', '[null]'], ['tags', 'Array(1)'],
    ['error', 'false'], ['outputId', '42'], ['model', 'null'],
  ]) {
    await t.test(`${field}=${expression}`, t => {
      const { child, files } = run(t, `record({ ...${JSON.stringify(valid)}, ${field}: ${expression} });`);
      assert.notEqual(child.status, 0);
      assert.match(child.stderr, /TypeError/);
      assert.deepEqual(files, []);
    });
  }
});
