# Heuristic EXPLAIN analysis with a standard-library parser and a thin CLI

Status: accepted (generated, pending human review)

## Context

The tool must read MySQL/MariaDB EXPLAIN exports in table and JSON form, apply six rules deterministically and offline, and propose index column orders from an optional query, without executing SQL or adding dependencies.

## Decision

Parse every export into a common Access model (pipe table, tab-separated, or JSON walked in sorted key order with depth and size limits), apply rules as pure functions over that model so both formats yield identical findings, derive index columns from the query with bounded regular expressions (equality, then range, then ORDER BY), and keep the CLI as Run(args, stdout, stderr, readFile) in the library package behind a thin main so it is testable with injected I/O.

## Consequences

Output is byte-stable and format-independent and needs no dependency. The query parser is heuristic (no subqueries, no comma joins) and row thresholds are estimates, so suggestions must be validated with a fresh EXPLAIN. Adding a rule means adding one function branch and a doc section.
