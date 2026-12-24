# Documentation

unnoise tells you whether a change to an LLM or agent system made it better, or whether the difference is noise. Start with the tutorial; it takes about five minutes and uses sample files from the repository.

## Start

- [Tutorial](tutorial.md): install unnoise, compare two runs, read the verdict, and gate on slices.
- [How it works](explanation.md): pairing, the interval, the four verdicts, the gating family, and why re-running until green is a trap.

## How-to guides

- [Compare promptfoo runs](promptfoo.md) straight from its JSON output.
- [Gate pull requests](github-action.md) with the GitHub Action, using a cached base run.
- [Plan how many cases you need](planning.md), and whether extra trials beat extra cases.
- [Find flaky cases and check judges](reliability.md): `unnoise flaky` and `unnoise judge-check`.
- [Emit results](emit.md) from Go tests, JavaScript runners, Intended, or any runner that writes JSONL.

## Reference

- [CLI reference](cli.md): commands, flags, the policy file, exit codes and JSON documents.
- [Record schema](schema.md): the `unnoise/v1` JSONL format every input is converted to.
- [Agent instructions](agents.md): a section to paste into a repository's `AGENTS.md`.
