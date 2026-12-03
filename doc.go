// Package mysqlexplaintuning is a small, dependency-free Go library: Interpret exported MySQL/MariaDB EXPLAIN output (tabular or JSON): full scans, filesort, temporary tables, poor key use; propose indexes and rewrites. Offline
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package mysqlexplaintuning
