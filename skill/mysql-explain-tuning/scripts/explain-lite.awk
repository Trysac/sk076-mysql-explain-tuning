# explain-lite.awk: SK076-R01 to SK076-R03 on an exported MySQL/MariaDB EXPLAIN (table or JSON).
# usage: awk -f explain-lite.awk plan.txt
# prints file:line: RULE message; exit 0 no findings, 1 findings, 2 usage error.
# JSON: MySQL keys (using_filesort, using_temporary_table) and MariaDB keys (filesort, temporary_table).
# R04 to R06 are not covered here; use the CLI or the PRO pack for them.
function trim(s) {
  gsub(/^[ \t]+|[ \t]+$/, "", s)
  return s
}
function report(line, rule, msg) {
  print FILENAME ":" line ": " rule " " msg
  found = 1
}
function json(text, nr,    value) {
  if (text ~ /"table_name"/) { pending = 0 }
  if (text ~ /"access_type"[ \t]*:[ \t]*"ALL"/) { pending = nr }
  if (text ~ /"(rows_examined_per_scan|rows)"[ \t]*:/ && pending > 0) {
    value = text
    sub(/^.*"(rows_examined_per_scan|rows)"[ \t]*:[ \t]*/, "", value)
    gsub(/[^0-9.eE+-]/, "", value)
    if (value + 0 >= limit) { report(pending, "SK076-R01", "type ALL scans about " value " rows") }
    pending = 0
  }
  if (text ~ /"using_filesort"[ \t]*:[ \t]*true/ || text ~ /"filesort"[ \t]*:[ \t]*\{/) { report(nr, "SK076-R02", "Using filesort") }
  if (text ~ /"using_temporary_table"[ \t]*:[ \t]*true/ || text ~ /"temporary_table"[ \t]*:[ \t]*\{/) { report(nr, "SK076-R03", "Using temporary") }
}
BEGIN {
  limit = 10000; found = 0; header = 0; pending = 0; usage = 0
  if (ARGC < 2) { print "usage: awk -f explain-lite.awk plan.txt" > "/dev/stderr"; usage = 1; exit 2 }
}
/^\+/ { next }
{
  cols = 0
  if ($0 ~ /^[ \t]*\|/) {
    text = $0
    sub(/^[ \t]*\|/, "", text)
    sub(/\|[ \t]*$/, "", text)
    cols = split(text, cell, "|")
  } else if (index($0, "\t") > 0) {
    cols = split($0, cell, "\t")
  }
  if (cols > 0) {
    if (header == 0) {
      for (i = 1; i <= cols; i++) { pos[tolower(trim(cell[i]))] = i }
      header = 1
      next
    }
    kind = trim(cell[pos["type"]])
    rows = trim(cell[pos["rows"]]) + 0
    extra = tolower(cell[pos["extra"]])
    if (kind == "ALL" && rows >= limit) { report(NR, "SK076-R01", "type ALL scans about " rows " rows") }
    if (index(extra, "using filesort") > 0) { report(NR, "SK076-R02", "Using filesort") }
    if (index(extra, "using temporary") > 0) { report(NR, "SK076-R03", "Using temporary") }
    next
  }
  line = $0
  gsub(/,"/, ",\n\"", line)
  parts = split(line, piece, "\n")
  for (i = 1; i <= parts; i++) { json(piece[i], NR) }
}
END { if (usage == 0) { exit found } }
