# Rules

All rules are heuristics over the optimizer estimates in an EXPLAIN export. Thresholds:
large table 10000 rows, many examined rows 1000, low filtered below 20 percent.

## SK076-R01

What: `type: ALL` (full table scan) with at least 10000 estimated rows.
Why: every query execution reads the whole table.
Fix: create an index on the filter and join columns, equality columns first.
Caveat: row counts are estimates; a full scan of a small or rarely queried table may be fine.

## SK076-R02

What: `Using filesort`.
Why: rows are sorted outside an index, which costs CPU and possibly disk.
Fix: extend the index so ORDER BY follows the equality columns, or sort fewer rows.
Caveat: a filesort on a handful of rows is cheap.

## SK076-R03

What: `Using temporary`.
Why: a temporary table is built for GROUP BY, DISTINCT, UNION or a derived table.
Fix: index the grouped columns or rewrite the derived step.
Caveat: small temporary tables stay in memory and may be harmless.

## SK076-R04

What: `key` is NULL although `possible_keys` is not empty.
Why: the optimizer saw candidate indexes and still chose none.
Fix: look for functions on the column, type or collation mismatch, or low selectivity; try a composite index.
Caveat: on tiny tables the optimizer rightly prefers a scan.

## SK076-R05

What: `filtered` below 20 percent with at least 1000 examined rows.
Why: most rows read are thrown away after the index lookup.
Fix: add columns of the discarded conditions to a composite index.
Caveat: `filtered` is a statistical estimate and can be far off.

## SK076-R06

What: `Using join buffer` (block nested loop or hash join).
Why: the joined table has no usable index on the join column.
Fix: index the join column of the joined table.
Caveat: a hash join on small inputs can be acceptable.
