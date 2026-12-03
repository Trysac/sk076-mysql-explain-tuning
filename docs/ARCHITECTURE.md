# Architecture

## Purpose

`github.com/Trysac/sk076-mysql-explain-tuning` is a small, dependency-free Go library. It interprets exported MySQL/MariaDB EXPLAIN output (tabular or JSON) and reports full scans, filesort, temporary tables and poor key use, and proposes indexes and rewrites. It works offline.

## Shape

```text
caller code --> package mysqlexplaintuning (repository root)
                    |
                    +-- pure functions, no I/O, no global mutable state
                    +-- cmd/mysqlexplain (thin CLI wrapper)
                    +-- internal/ (optional private helpers)
```

- **Public API**: every exported identifier of the root package. Unexported identifiers and `internal/` packages may change without a major version.
- **Errors**: invalid input returns an error. The library does not panic on input, print or exit.
- **Side effects**: none. The library reads no environment variables and opens no network connections. Any future feature that needs I/O must accept an interface (`io.Reader` or a small custom one) and be recorded in an ADR.

## Quality contract

`scripts/check.sh` defines the local gates. See [TESTING.md](TESTING.md).

## Decisions

Architecture decisions are recorded in `docs/decisions/` as numbered ADRs.
