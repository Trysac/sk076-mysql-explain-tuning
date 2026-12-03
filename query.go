package mysqlexplaintuning

import (
	"regexp"
	"strings"
)

const identPattern = `[A-Za-z_][A-Za-z0-9_$]*`

const refPattern = `(?i)\b(?:from|join)\s+\x60?(` + identPattern + `)\x60?(?:\s+(?:as\s+)?\x60?(` + identPattern + `)\x60?)?`

const condPattern = `(?i)(?:\x60?(` + identPattern + `)\x60?\.)?\x60?(` + identPattern + `)\x60?\s*(<=>|>=|<=|<>|!=|=|>|<|\bin\b|\blike\b|\bbetween\b)`

const orderColPattern = `^\x60?(` + identPattern + `)\x60?(?:\.\x60?(` + identPattern + `)\x60?)?`

var reString = regexp.MustCompile(`'(?:[^'\\]|\\.|'')*'|"(?:[^"\\]|\\.)*"`)

var reComment = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\n]*`)

var reRef = regexp.MustCompile(refPattern)

var reCond = regexp.MustCompile(condPattern)

var reWhere = regexp.MustCompile(`(?i)\bwhere\b`)

var reEnd = regexp.MustCompile(`(?i)\b(?:group\s+by|order\s+by|limit|having|union|for\s+update)\b`)

var reOrder = regexp.MustCompile(`(?i)\border\s+by\b`)

var reOrderCol = regexp.MustCompile(orderColPattern)

var keywords = map[string]bool{
	"and": true, "or": true, "not": true, "is": true, "null": true, "where": true,
	"like": true, "in": true, "between": true, "exists": true, "case": true, "when": true,
	"then": true, "else": true, "end": true, "interval": true, "true": true, "false": true,
	"join": true, "on": true, "left": true, "right": true, "inner": true, "outer": true,
	"cross": true, "natural": true, "group": true, "order": true, "limit": true, "using": true,
	"set": true, "union": true, "having": true, "straight_join": true, "for": true,
	"select": true, "as": true, "use": true, "force": true, "ignore": true,
}

type colRef struct {
	table string
	col   string
	eq    bool
}

// Query is the part of a SQL statement used to order index columns. It never executes SQL.
type Query struct {
	aliases map[string]string
	tables  map[string]struct{}
	conds   []colRef
	order   []colRef
}

// ParseQuery extracts tables, WHERE conditions and ORDER BY columns from sql.
// It enforces MaxQueryBytes and returns *Error on failure.
func ParseQuery(sql string) (*Query, error) {
	if len(sql) > MaxQueryBytes {
		return nil, newErr(CodeTooLarge, "query exceeds the size limit")
	}
	clean := reComment.ReplaceAllString(sql, " ")
	clean = reString.ReplaceAllString(clean, "?")
	if strings.TrimSpace(clean) == "" {
		return nil, newErr(CodeInvalidQuery, "query is empty")
	}
	q := &Query{aliases: map[string]string{}, tables: map[string]struct{}{}}
	rest := clean
	for {
		loc := reRef.FindStringSubmatchIndex(rest)
		if loc == nil {
			break
		}
		name := strings.ToLower(rest[loc[2]:loc[3]])
		alias := ""
		if loc[4] >= 0 {
			alias = strings.ToLower(rest[loc[4]:loc[5]])
		}
		next := loc[1]
		if keywords[alias] {
			// The "alias" is really the next clause keyword (for example JOIN): do not consume it.
			alias = ""
			next = loc[3]
		}
		rest = rest[next:]
		if keywords[name] {
			continue
		}
		q.tables[name] = struct{}{}
		q.aliases[name] = name
		if alias != "" {
			q.aliases[alias] = name
		}
	}
	if loc := reWhere.FindStringIndex(clean); loc != nil {
		where := clean[loc[1]:]
		if end := reEnd.FindStringIndex(where); end != nil {
			where = where[:end[0]]
		}
		q.addConds(where)
	}
	if loc := reOrder.FindStringIndex(clean); loc != nil {
		order := clean[loc[1]:]
		if end := reEnd.FindStringIndex(order); end != nil {
			order = order[:end[0]]
		}
		q.addOrder(order)
	}
	return q, nil
}

func (q *Query) resolve(qualifier string) (string, bool) {
	if qualifier == "" {
		if len(q.tables) != 1 {
			return "", false
		}
		for t := range q.tables {
			return t, true
		}
	}
	t, ok := q.aliases[strings.ToLower(qualifier)]
	return t, ok
}

func (q *Query) addConds(where string) {
	for _, m := range reCond.FindAllStringSubmatch(where, -1) {
		col := strings.ToLower(m[2])
		if keywords[col] {
			continue
		}
		table, ok := q.resolve(m[1])
		if !ok {
			continue
		}
		op := strings.ToLower(m[3])
		q.conds = append(q.conds, colRef{table: table, col: col, eq: op == "=" || op == "<=>" || op == "in"})
	}
}

func (q *Query) addOrder(order string) {
	var refs []colRef
	for _, piece := range strings.Split(order, ",") {
		piece = strings.TrimSpace(piece)
		m := reOrderCol.FindStringSubmatch(piece)
		if m == nil {
			return
		}
		rest := strings.ToLower(strings.TrimSpace(piece[len(m[0]):]))
		if rest != "" && rest != "asc" && rest != "desc" {
			return
		}
		qualifier, col := "", m[1]
		if m[2] != "" {
			qualifier, col = m[1], m[2]
		}
		table, ok := q.resolve(qualifier)
		if !ok {
			return
		}
		refs = append(refs, colRef{table: table, col: strings.ToLower(col)})
	}
	q.order = refs
}

func (q *Query) canon(table string) string {
	lower := strings.ToLower(table)
	if t, ok := q.aliases[lower]; ok {
		return t
	}
	return lower
}

// IndexColumns returns the proposed composite index columns for a table or alias:
// equality columns first, then range columns, then ORDER BY columns when withOrder
// is set and no range column precedes them.
func (q *Query) IndexColumns(table string, withOrder bool) []string {
	t := q.canon(table)
	seen := map[string]bool{}
	var eq, rng []string
	for _, c := range q.conds {
		if c.table != t || seen[c.col] {
			continue
		}
		seen[c.col] = true
		if c.eq {
			eq = append(eq, c.col)
		} else {
			rng = append(rng, c.col)
		}
	}
	cols := append(eq, rng...)
	if withOrder && len(rng) == 0 && len(q.order) > 0 {
		for _, o := range q.order {
			if o.table != t {
				return cols
			}
		}
		for _, o := range q.order {
			if !seen[o.col] {
				seen[o.col] = true
				cols = append(cols, o.col)
			}
		}
	}
	return cols
}
