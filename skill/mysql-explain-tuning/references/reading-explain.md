# Reading EXPLAIN

| Column | Look for |
|---|---|
| type | `ALL` is a full scan; `index` scans a whole index; `range`, `ref`, `eq_ref`, `const` are better |
| possible_keys | indexes the optimizer considered |
| key | index actually used; NULL means none |
| rows | estimated rows examined; large values on `ALL` are the first target |
| filtered | percent of rows kept after conditions; low means wasted reads |
| Extra | `Using filesort`, `Using temporary`, `Using join buffer` are warning signs |

## Checklist

- Full scan on a large table: index the WHERE and JOIN columns.
- Filesort: put the ORDER BY columns right after the equality columns of the index.
- Temporary table: index the GROUP BY or DISTINCT columns.
- key NULL with possible_keys: look for functions on the column or type mismatches.
- Index column order: equality first, one range column last (columns after a range are not used for lookups).

In `FORMAT=JSON` the same facts appear as `access_type`, `rows_examined_per_scan`, `using_filesort`, `using_temporary_table`.
