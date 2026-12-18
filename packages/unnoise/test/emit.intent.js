import { intent } from 'intended';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, readdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawn } from 'node:child_process';

const moduleUrl = new URL('../index.js', import.meta.url).href;
const root = fileURLToPath(new URL('../../../', import.meta.url));
const valid = { suite: 'tickets', caseId: 'refund-01', scorer: 'correctness', score: 1 };

// Async, so a slow child never blocks the worker the other intents share.
function exec(command, args, options) {
  const child = spawn(command, args, options);
  return new Promise((resolve, reject) => {
    let stdout = '', stderr = '';
    child.stdout.setEncoding('utf8').on('data', chunk => { stdout += chunk; });
    child.stderr.setEncoding('utf8').on('data', chunk => { stderr += chunk; });
    child.on('error', reject);
    child.on('close', status => resolve({ status, stdout, stderr }));
  });
}

async function run(t, code, enabled = true, runId = '') {
  const dir = mkdtempSync(join(tmpdir(), 'unnoise-emit-'));
  t.cleanup(() => rmSync(dir, { recursive: true, force: true }));
  const child = await exec(process.execPath, ['--input-type=module', '-e',
    `import { record } from ${JSON.stringify(moduleUrl)}; ${code}`], {
    env: { ...process.env, UNNOISE_OUT: enabled ? dir : '', UNNOISE_RUN_ID: runId },
  });
  const files = readdirSync(dir);
  return { child, dir, files, records: files.flatMap(f => readFileSync(join(dir, f), 'utf8').trim().split('\n').map(JSON.parse)) };
}

intent.concurrent('unset output is a no-op, including validation')
  .given('an invalid record call with output disabled', () => ({ code: 'record(null);' }))
  .when('the child process runs', ({ code }, t) => run(t, code, false))
  .then('it succeeds without creating output', ({ child, files }) => {
    assert.equal(child.status, 0, child.stderr);
    assert.deepEqual(files, []);
  });

// The CLI step compiles unnoise with go run: seconds on a cold build cache.
intent.concurrent('appends with defaults and maps fields; CLI accepts the directory', { timeout: 120_000 })
  .given('two record calls with mapped fields and defaults', () => {
    const first = { ...valid, trial: 2, outputId: 'output', pass: true, tags: ['category:refunds'], costUsd: 0.01,
      latencyMs: 12, tokens: 42, model: 'model', configHash: 'cfg', commit: 'abc' };
    return { code: `record(${JSON.stringify(first)}); record({ ...${JSON.stringify(valid)}, caseId: 'second', score: 0 });` };
  })
  .when('the child process runs', ({ code }, t) => run(t, code, true, 'base'))
  .then('it appends both records with the expected fields', ({ child, files, records }) => {
    assert.equal(child.status, 0, child.stderr);
    assert.equal(files.length, 1);
    assert.match(files[0], /-\d+\.jsonl$/);
    assert.deepEqual(records[0], { schema: 'unnoise/v1', run_id: 'base', suite: 'tickets', case_id: 'refund-01',
      scorer: 'correctness', trial: 2, output_id: 'output', pass: true, tags: ['category:refunds'], cost_usd: 0.01,
      latency_ms: 12, tokens: 42, model: 'model', config_hash: 'cfg', commit: 'abc', score: 1 });
    assert.equal(records[1].score, 0);
    assert.equal(records[1].output_id, 'second/0');
  })
  .and('the CLI accepts the directory as two records', async ({ dir }) => {
    const cli = await exec('go', ['run', '-buildvcs=false', './cmd/unnoise', 'ingest', dir], {
      cwd: root, env: { ...process.env, GOCACHE: resolve(root, '.cache/go-build') },
    });
    assert.equal(cli.status, 0, cli.stderr);
    assert.equal(cli.stdout.trim().split('\n').length, 2);
  });

intent.concurrent('default run, pass-only, and errors omit score')
  .given('a pass-only record and an errored record', () => ({
    code: `record({ suite: 's', caseId: 'pass', scorer: 'p', pass: false });
      record({ suite: 's', caseId: 'error', scorer: 'p', error: 'crashed', score: NaN });`,
  }))
  .when('the child process runs', ({ code }, t) => run(t, code))
  .then('it uses the default run, derives the pass score, and omits the error score', ({ child, records }) => {
    assert.equal(child.status, 0, child.stderr);
    assert.equal(records[0].run_id, 'js');
    assert.equal(records[0].score, 0);
    assert.equal(records[1].error, 'crashed');
    assert.ok(!('score' in records[1]));
  });

for (const [field, expression] of [
  ['score', '2'], ['score', '-1'], ['score', 'NaN'], ['score', 'Infinity'], ['score', 'undefined'], ['score', 'null'],
  ['scorer', "''"], ['suite', "''"], ['caseId', "''"], ['trial', '-1'], ['trial', '0.5'],
  ['trial', 'null'], ['costUsd', 'Infinity'], ['tokens', 'NaN'], ['latencyMs', 'null'], ['pass', '1'], ['tags', '[null]'], ['tags', 'Array(1)'],
  ['error', 'false'], ['outputId', '42'], ['model', 'null'],
]) {
  intent.concurrent(`invalid ${field}=${expression} throws before creating output`)
    .given('an invalid record call', () => ({ code: `record({ ...${JSON.stringify(valid)}, ${field}: ${expression} });` }))
    .when('the child process runs', ({ code }, t) => run(t, code))
    .then('it throws a TypeError without creating output', ({ child, files }) => {
      assert.notEqual(child.status, 0, `${field}=${expression} must be rejected`);
      assert.match(child.stderr, /TypeError/);
      assert.deepEqual(files, []);
    });
}
