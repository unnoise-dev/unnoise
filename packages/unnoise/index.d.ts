/** One observation, with stable suite and case names for pairing across runs. */
export interface Result {
  suite: string;
  caseId: string;
  scorer: string;
  score?: number;
  pass?: boolean;
  trial?: number;
  outputId?: string;
  tags?: string[];
  costUsd?: number;
  latencyMs?: number;
  tokens?: number;
  model?: string;
  configHash?: string;
  commit?: string;
  error?: string;
}

/** Append synchronously when UNNOISE_OUT is set; invalid observations throw. */
export function record(result: Result): void;
