# Project record

## Objective

Interpret exported MySQL/MariaDB EXPLAIN output (tabular or JSON): full scans, filesort, temporary tables and poor key use. Propose indexes and rewrites. The tool runs offline and executes no SQL.

## Scope

- In scope: the public API documented in [README.md](../README.md), the `mysqlexplain` CLI with `--format json|md`, rules SK076-R01 to R06, and the lite and pro agent skill packs.
- Out of scope: connecting to MySQL, measured EXPLAIN ANALYZE, server configuration tuning, and anything that needs dependencies or I/O without an accepted ADR.

## Timeline

| Date | Event |
|---|---|
| 2026 | Repository created from the factory utility template. |

## Effort metrics

Measured values only; a value that has not been measured stays "pending measurement".

| Metric | Value |
|---|---|
| Tokens (input / output) | 754909 / 227051 |
| Hours (human) | pending measurement |
| Cost (USD) | 1.6303 |

## Factory run sk076 (measured from API usage)

| Date (UTC) | Phase | Model | Batch | Input | Output | Cache write | Cache read | Cost (USD) |
|---|---|---|---|---|---|---|---|---|
| 2026-12-03 | generation | claude-sonnet-5-5 | yes | 4415 | 128000 | 0 | 5250 | 0.6447 |
| 2026-12-03 | generation | claude-sonnet-5-5 | yes | 4415 | 66302 | 0 | 5250 | 0.3362 |
| 2026-12-03 | fix-1 | claude-sonnet-5-5 | no | 14 | 3072 | 22281 | 161446 | 0.1026 |
| 2026-12-03 | fix-2 | claude-sonnet-5-5 | no | 10 | 1793 | 9933 | 81688 | 0.0510 |
| 2026-12-03 | audit | claude-sonnet-5-5 | no | 10 | 6649 | 47808 | 106970 | 0.1967 |
| 2026-12-03 | fix-3 | claude-sonnet-5-5 | no | 20 | 13532 | 36431 | 314001 | 0.2578 |
| 2026-12-03 | fix-4 | claude-sonnet-5-5 | no | 8 | 927 | 8608 | 62262 | 0.0370 |
| 2026-12-03 | docs | claude-haiku-5-5 | no | 9150 | 6776 | 0 | 0 | 0.0043 |

Total: $1.6303. Prices: Anthropic list prices. Providers serve the current version of each model id, so the date tells which version answered; versions, launch stages and price sources per line are in the factory's model register (docs/MODELS.md).
