# Usage

```text
mysqlexplain check FILE [--query FILE] [--format json|md]
```

- `FILE`: an EXPLAIN export. Accepted: the pipe table printed by the mysql client,
  tab-separated output with a header line, or `EXPLAIN FORMAT=JSON` output.
- `--query FILE`: the SQL of the query. Used only to order index columns:
  equality columns first, then one range column, then ORDER BY columns when no
  range column precedes them. The SQL is parsed with regular expressions and never run.
- `--format json|md`: output format, default `json` (`{"findings": [...], "count": N}`).

Flags also accept the `--flag=value` form. `mysqlexplain --help` prints the synopsis.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | no findings |
| 1 | at least one finding |
| 2 | usage error, unreadable file, or input over a size limit |

## Limits

Plan 4 MiB, query 1 MiB, JSON nesting 64, 1000 table accesses per plan. Errors are
printed to stderr as `error: <code>: <message>` with codes `too_large`, `too_deep`,
`invalid_plan`, `invalid_query`.
