import { mkdirSync, openSync, writeSync } from 'node:fs';
import { basename, join } from 'node:path';

let fd;

/**
 * Append an observation to the process file, or do nothing without UNNOISE_OUT.
 * Set output environment variables before the first call; the file stays open.
 * @param {import('./index.js').Result} result
 * @throws {TypeError} When an enabled observation violates unnoise/v1.
 */
export function record(result) {
  const dir = process.env.UNNOISE_OUT;
  if (!dir) return;
  const r = {
    schema: 'unnoise/v1',
    run_id: process.env.UNNOISE_RUN_ID || 'js',
    suite: result.suite,
    case_id: result.caseId,
    scorer: result.scorer,
    trial: result.trial === undefined ? 0 : result.trial,
    output_id: result.outputId,
    pass: result.pass,
    tags: result.tags,
    cost_usd: result.costUsd,
    latency_ms: result.latencyMs,
    tokens: result.tokens,
    model: result.model,
    config_hash: result.configHash,
    commit: result.commit,
    error: result.error,
  };
  for (const key of ['suite', 'case_id', 'scorer']) {
    if (typeof r[key] !== 'string' || !r[key]) throw new TypeError(`${key}: required nonempty string`);
  }
  for (const key of ['output_id', 'model', 'config_hash', 'commit', 'error']) {
    if (r[key] !== undefined && typeof r[key] !== 'string') throw new TypeError(`${key}: must be a string`);
  }
  if (!Number.isSafeInteger(r.trial) || r.trial < 0) throw new TypeError('trial: must be a nonnegative safe integer');
  if (r.pass !== undefined && typeof r.pass !== 'boolean') throw new TypeError('pass: must be boolean');
  if (r.tags !== undefined && (!Array.isArray(r.tags) || Array.from(r.tags).some(t => typeof t !== 'string'))) {
    throw new TypeError('tags: must be an array of strings');
  }
  for (const key of ['cost_usd', 'latency_ms', 'tokens']) {
    if (r[key] !== undefined && !Number.isFinite(r[key])) throw new TypeError(`${key}: must be finite`);
  }
  if (!r.error) {
    r.score = result.score === undefined ? (r.pass === undefined ? undefined : Number(r.pass)) : result.score;
    if (!Number.isFinite(r.score) || r.score < 0 || r.score > 1) throw new TypeError('score: must be finite and in [0, 1]');
  }
  r.output_id ||= `${r.case_id}/${r.trial}`;
  const data = Buffer.from(`${JSON.stringify(r)}\n`);
  if (fd === undefined) {
    mkdirSync(dir, { recursive: true });
    const name = basename(process.argv[1] || process.argv[0]).replace(/\.test$/, '').replace(/[^a-zA-Z0-9._-]/g, '_');
    fd = openSync(join(dir, `${name}-${process.pid}.jsonl`), 'a');
  }
  if (writeSync(fd, data) !== data.length) throw new Error('emit: short write');
}
