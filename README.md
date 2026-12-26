# mysql-explain-tuning

Turn an exported MySQL/MariaDB `EXPLAIN` (table or `FORMAT=JSON`) into concrete actions: which index to create and which rewrite to try. Offline: no network, no environment reads, no SQL is executed.

## Problem

Web developers with slow MySQL/MariaDB queries often have the `EXPLAIN` output but do not know how to read it or which index to create. The tool reads the exported plan and reports findings per table, with index and rewrite suggestions.

Rules: SK076-R01 full scan on a large table (type ALL), R02 Using filesort, R03 Using temporary, R04 key NULL with possible_keys, R05 low filtered with many rows examined, R06 Using join buffer (join without an index).

## Install

```sh
go install github.com/Trysac/sk076-mysql-explain-tuning/cmd/mysqlexplain@latest
```

The agent skill (free lite version, awk scripts that need no build) lives in `skill/mysql-explain-tuning/`. To use it in an agent, copy the folder `skill/mysql-explain-tuning/` to where it looks for skills (Claude Code: `~/.claude/skills/`), start a new session and ask for the task ("Read this MySQL EXPLAIN.") or call `/mysql-explain-tuning`.

## Usage

```sh
mysqlexplain check plan.json --query q.sql --format md
```

Example output:

```text
# MySQL EXPLAIN findings

Findings: 1

## Table `orders`

- **SK076-R01** (error): Full table scan (type ALL) over about 1000000 rows.
  - Suggestion: CREATE INDEX idx_orders_status_created_at ON orders (status, created_at);
```

Flags: `--query FILE` orders index columns (equality, range, ORDER BY); `--format json|md` (default `json`). Output order is stable across runs. See [docs/usage.md](docs/usage.md) and [docs/rules.md](docs/rules.md).

Library usage:

```go
package main
import (
"fmt"
mysqlexplaintuning "github.com/Trysac/sk076-mysql-explain-tuning"
)
func main() {
plan, _ := mysqlexplaintuning.ParsePlan([]byte(`{"query_block":{"table":{"table_name":"t","access_type":"ALL","rows_examined_per_scan":100000}}}`))
fmt.Println(len(mysqlexplaintuning.Analyze(plan, nil)))
}
```

## Public API

- `ParsePlan(data []byte)` parses a tabular or `FORMAT=JSON` EXPLAIN. Invalid input returns an error; the library does not panic.
- `Analyze(plan, query)` applies rules R01 to R06 and returns the findings. A nil query skips the index column ordering from the query text.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | no findings |
| 1 | findings reported |
| 2 | usage error or unreadable input |

## Limits

Plans up to 4 MiB, queries up to 1 MiB, JSON depth 64, 1000 table accesses. The heuristics (row thresholds, query parsing) are approximations: validate every change with a fresh EXPLAIN from your own server.

## Security

See [docs/SECURITY.md](docs/SECURITY.md) for the threat model.
