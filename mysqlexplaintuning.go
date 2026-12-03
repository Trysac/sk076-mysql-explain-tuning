package mysqlexplaintuning

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// MaxPlanBytes is the largest EXPLAIN export accepted by ParsePlan.
const MaxPlanBytes = 4 << 20

// MaxQueryBytes is the largest query accepted by ParseQuery.
const MaxQueryBytes = 1 << 20

// MaxDepth is the deepest JSON nesting accepted in a plan.
const MaxDepth = 64

// MaxTables is the largest number of table accesses accepted in a plan.
const MaxTables = 1000

// LargeTableRows is the examined-row count from which a full scan is reported by SK076-R01.
const LargeTableRows = 10000

// FilteredLow is the filtered percentage below which SK076-R05 may fire.
const FilteredLow = 20.0

// ManyRowsExamined is the examined-row count from which a low filtered value is reported by SK076-R05.
const ManyRowsExamined = 1000

// CodeUsage is the error code for invalid command-line usage.
const CodeUsage = "usage"

// CodeTooLarge is the error code for input that exceeds a size limit.
const CodeTooLarge = "too_large"

// CodeTooDeep is the error code for JSON nested beyond MaxDepth.
const CodeTooDeep = "too_deep"

// CodeInvalidPlan is the error code for an unreadable EXPLAIN export.
const CodeInvalidPlan = "invalid_plan"

// CodeInvalidQuery is the error code for an unusable query.
const CodeInvalidQuery = "invalid_query"

// RuleFullScan is the id of the full table scan rule.
const RuleFullScan = "SK076-R01"

// RuleFilesort is the id of the filesort rule.
const RuleFilesort = "SK076-R02"

// RuleTemporary is the id of the temporary table rule.
const RuleTemporary = "SK076-R03"

// RuleKeyUnused is the id of the unused possible keys rule.
const RuleKeyUnused = "SK076-R04"

// RuleLowFiltered is the id of the low filtered percentage rule.
const RuleLowFiltered = "SK076-R05"

// RuleJoinBuffer is the id of the join buffer rule.
const RuleJoinBuffer = "SK076-R06"

// SeverityError marks findings that are almost always worth fixing.
const SeverityError = "error"

// SeverityWarning marks findings that depend on workload.
const SeverityWarning = "warning"

const genericIndex = "Add an index on the columns used in WHERE and JOIN conditions of this table (equality columns first, then one range column); pass --query for a concrete column order."

const genericSort = "Add or extend an index so ORDER BY follows it (equality filter columns first, then the ORDER BY columns), or reduce the rows that are sorted."

const genericTemp = "Index the GROUP BY or DISTINCT columns, or rewrite the query to avoid the derived or temporary step."

const genericKey = "Check why the optimizer skips the listed keys (function on the column, type or collation mismatch, low selectivity) and consider a composite index."

const genericFilter = "Add a more selective composite index so rows are filtered inside the index instead of after reading them."

const genericJoin = "Add an index on the join column of this table so the join does not need a join buffer."

// Error is the base error of the library. Code is stable and machine-readable.
type Error struct {
	// Code is a stable machine-readable identifier.
	Code string

	// Message is a short description of at most 200 characters.
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}

func newErr(code, message string) *Error {
	return &Error{Code: code, Message: truncate(message, 200)}
}

// Access is one table access step of an EXPLAIN plan.
type Access struct {
	// Table is the table name or alias shown by EXPLAIN.
	Table string

	// Type is the access type (ALL, index, range, ref, const, ...).
	Type string

	// PossibleKeys lists the indexes the optimizer considered.
	PossibleKeys []string

	// Key is the index chosen, empty when NULL.
	Key string

	// Rows is the estimated number of rows examined.
	Rows float64

	// Filtered is the estimated percentage of rows kept (100 when unknown).
	Filtered float64

	// Filesort reports Using filesort for this step.
	Filesort bool

	// Temporary reports Using temporary for this step.
	Temporary bool

	// JoinBuffer reports Using join buffer for this step.
	JoinBuffer bool
}

// Finding is one rule hit.
type Finding struct {
	// Rule is the rule id, for example SK076-R01.
	Rule string `json:"rule"`

	// Severity is error or warning.
	Severity string `json:"severity"`

	// Table is the table the finding belongs to.
	Table string `json:"table"`

	// Message explains the finding.
	Message string `json:"message"`

	// Suggestion proposes an index or a rewrite.
	Suggestion string `json:"suggestion"`
}

// Report is the JSON document printed by the CLI.
type Report struct {
	// Findings lists every finding in plan order.
	Findings []Finding `json:"findings"`

	// Count is the number of findings.
	Count int `json:"count"`
}

// ParsePlan reads an EXPLAIN export (pipe table, tab-separated, or FORMAT=JSON).
// It enforces MaxPlanBytes, MaxDepth and MaxTables and returns *Error on failure.
func ParsePlan(data []byte) ([]Access, error) {
	if len(data) > MaxPlanBytes {
		return nil, newErr(CodeTooLarge, "plan exceeds the size limit")
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return nil, newErr(CodeInvalidPlan, "plan is empty")
	}
	var plan []Access
	var err error
	if text[0] == '{' || text[0] == '[' {
		plan, err = parseJSON(text)
	} else {
		plan, err = parseTable(text)
	}
	if err != nil {
		return nil, err
	}
	if len(plan) == 0 {
		return nil, newErr(CodeInvalidPlan, "plan has no table accesses")
	}
	return plan, nil
}

func parseJSON(text string) ([]Access, error) {
	var root any
	if err := json.Unmarshal([]byte(text), &root); err != nil {
		return nil, newErr(CodeInvalidPlan, "plan is not valid JSON")
	}
	w := &walker{}
	if err := w.walk(root, 0); err != nil {
		return nil, err
	}
	return w.out, nil
}

type walker struct {
	out []Access
	fs  bool
	tmp bool
	jb  bool
}

func (w *walker) walk(node any, depth int) error {
	if depth > MaxDepth {
		return newErr(CodeTooDeep, "plan nesting exceeds the depth limit")
	}
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			if err := w.walk(item, depth+1); err != nil {
				return err
			}
		}
	case map[string]any:
		return w.walkMap(v, depth)
	}
	return nil
}

func (w *walker) walkMap(v map[string]any, depth int) error {
	prevFS, prevTmp := w.fs, w.tmp
	_, isTable := v["table_name"]
	if isTable {
		a := accessFromJSON(v)
		a.Filesort = a.Filesort || w.fs
		a.Temporary = a.Temporary || w.tmp
		a.JoinBuffer = a.JoinBuffer || w.jb
		w.fs = false
		w.tmp = false
		w.out = append(w.out, a)
		if len(w.out) > MaxTables {
			return newErr(CodeTooLarge, "plan has too many table accesses")
		}
	} else {
		_, mariaSort := v["filesort"].(map[string]any)
		_, mariaTmp := v["temporary_table"].(map[string]any)
		w.fs = w.fs || v["using_filesort"] == true || mariaSort
		w.tmp = w.tmp || v["using_temporary_table"] == true || mariaTmp
	}
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	prevJB := w.jb
	for _, k := range keys {
		w.jb = prevJB || k == "block-nl-join"
		if err := w.walk(v[k], depth+1); err != nil {
			return err
		}
	}
	w.jb = prevJB
	if !isTable {
		w.fs = prevFS && w.fs
		w.tmp = prevTmp && w.tmp
	}
	return nil
}

func str(x any) string {
	if s, ok := x.(string); ok {
		return s
	}
	return ""
}

func num(x any, def float64) float64 {
	switch t := x.(type) {
	case float64:
		return t
	case string:
		return parseNumber(t, def)
	}
	return def
}

func parseNumber(s string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return def
	}
	return v
}

func accessFromJSON(v map[string]any) Access {
	a := Access{}
	a.Table = str(v["table_name"])
	a.Type = str(v["access_type"])
	a.Key = str(v["key"])
	if keys, ok := v["possible_keys"].([]any); ok {
		for _, k := range keys {
			if s, isStr := k.(string); isStr && s != "" {
				a.PossibleKeys = append(a.PossibleKeys, s)
			}
		}
	}
	a.Rows = num(v["rows_examined_per_scan"], -1)
	if a.Rows < 0 {
		a.Rows = num(v["rows"], 0)
	}
	a.Filtered = num(v["filtered"], 100)
	a.Filesort = v["using_filesort"] == true
	a.Temporary = v["using_temporary_table"] == true
	a.JoinBuffer = v["using_join_buffer"] != nil
	return a
}

func parseTable(text string) ([]Access, error) {
	var header map[string]int
	var out []Access
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "+") {
			continue
		}
		var cells []string
		switch {
		case strings.HasPrefix(line, "|"):
			inner := strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
			cells = strings.Split(inner, "|")
		case strings.Contains(line, "\t"):
			cells = strings.Split(line, "\t")
		default:
			continue
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if header == nil {
			header = map[string]int{}
			for i, c := range cells {
				header[strings.ToLower(c)] = i
			}
			_, hasTable := header["table"]
			_, hasType := header["type"]
			if !hasTable || !hasType {
				return nil, newErr(CodeInvalidPlan, "header needs table and type columns")
			}
			continue
		}
		a, ok := rowFromCells(header, cells)
		if !ok {
			continue
		}
		out = append(out, a)
		if len(out) > MaxTables {
			return nil, newErr(CodeTooLarge, "plan has too many table accesses")
		}
	}
	return out, nil
}

func cell(header map[string]int, cells []string, name string) string {
	i, ok := header[name]
	if !ok || i >= len(cells) {
		return ""
	}
	if strings.EqualFold(cells[i], "NULL") {
		return ""
	}
	return cells[i]
}

func rowFromCells(header map[string]int, cells []string) (Access, bool) {
	table := cell(header, cells, "table")
	if table == "" {
		return Access{}, false
	}
	extra := strings.ToLower(cell(header, cells, "extra"))
	a := Access{}
	a.Table = table
	a.Type = cell(header, cells, "type")
	a.Key = cell(header, cells, "key")
	a.Rows = parseNumber(cell(header, cells, "rows"), 0)
	a.Filtered = parseNumber(cell(header, cells, "filtered"), 100)
	a.Filesort = strings.Contains(extra, "using filesort")
	a.Temporary = strings.Contains(extra, "using temporary")
	a.JoinBuffer = strings.Contains(extra, "using join buffer")
	for _, k := range strings.Split(cell(header, cells, "possible_keys"), ",") {
		k = strings.TrimSpace(k)
		if k != "" {
			a.PossibleKeys = append(a.PossibleKeys, k)
		}
	}
	return a, true
}

func formatRows(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func newFinding(rule, severity string, a Access, message, suggestion string) Finding {
	return Finding{Rule: rule, Severity: severity, Table: a.Table, Message: message, Suggestion: suggestion}
}

// Analyze applies rules SK076-R01 to SK076-R06 to the plan. The query may be nil.
// The result is never nil and follows plan order, then rule order.
func Analyze(plan []Access, q *Query) []Finding {
	findings := []Finding{}
	for _, a := range plan {
		if strings.EqualFold(a.Type, "ALL") && a.Rows >= LargeTableRows {
			msg := fmt.Sprintf("Full table scan (type ALL) over about %s rows.", formatRows(a.Rows))
			findings = append(findings, newFinding(RuleFullScan, SeverityError, a, msg, suggestion(q, a.Table, false, genericIndex)))
		}
		if a.Filesort {
			msg := "Using filesort: rows are sorted outside an index."
			findings = append(findings, newFinding(RuleFilesort, SeverityWarning, a, msg, suggestion(q, a.Table, true, genericSort)))
		}
		if a.Temporary {
			msg := "Using temporary: a temporary table is built for this step."
			findings = append(findings, newFinding(RuleTemporary, SeverityWarning, a, msg, genericTemp))
		}
		if a.Key == "" && len(a.PossibleKeys) > 0 {
			msg := fmt.Sprintf("No index used (key is NULL) although possible_keys lists: %s.", strings.Join(a.PossibleKeys, ", "))
			findings = append(findings, newFinding(RuleKeyUnused, SeverityError, a, msg, suggestion(q, a.Table, false, genericKey)))
		}
		if a.Filtered < FilteredLow && a.Rows >= ManyRowsExamined {
			msg := fmt.Sprintf("Only %s%% of the %s examined rows survive the filter.", formatRows(a.Filtered), formatRows(a.Rows))
			findings = append(findings, newFinding(RuleLowFiltered, SeverityWarning, a, msg, suggestion(q, a.Table, false, genericFilter)))
		}
		if a.JoinBuffer {
			msg := "Using join buffer: the join has no usable index on this table."
			findings = append(findings, newFinding(RuleJoinBuffer, SeverityWarning, a, msg, suggestion(q, a.Table, false, genericJoin)))
		}
	}
	return findings
}

func suggestion(q *Query, table string, withOrder bool, generic string) string {
	if q == nil {
		return generic
	}
	cols := q.IndexColumns(table, withOrder)
	if len(cols) == 0 {
		return generic
	}
	name := q.canon(table)
	index := "idx_" + name + "_" + strings.Join(cols, "_")
	index = truncate(index, 64)
	return fmt.Sprintf("CREATE INDEX %s ON %s (%s);", index, name, strings.Join(cols, ", "))
}

// Render formats findings as "json" or "md". Any other format returns an *Error.
func Render(findings []Finding, format string) (string, error) {
	switch format {
	case "json":
		report := Report{Findings: findings, Count: len(findings)}
		if report.Findings == nil {
			report.Findings = []Finding{}
		}
		data, _ := json.MarshalIndent(report, "", "  ")
		return string(data) + "\n", nil
	case "md":
		return renderMarkdown(findings), nil
	}
	return "", newErr(CodeUsage, "format must be json or md")
}

func renderMarkdown(findings []Finding) string {
	var b strings.Builder
	b.WriteString("# MySQL EXPLAIN findings\n\n")
	if len(findings) == 0 {
		b.WriteString("No findings.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Findings: %d\n", len(findings))
	var order []string
	groups := map[string][]Finding{}
	for _, f := range findings {
		if _, ok := groups[f.Table]; !ok {
			order = append(order, f.Table)
		}
		groups[f.Table] = append(groups[f.Table], f)
	}
	for _, t := range order {
		fmt.Fprintf(&b, "\n## Table `%s`\n\n", t)
		for _, f := range groups[t] {
			fmt.Fprintf(&b, "- **%s** (%s): %s\n", f.Rule, f.Severity, f.Message)
			fmt.Fprintf(&b, "  - Suggestion: %s\n", f.Suggestion)
		}
	}
	return b.String()
}
