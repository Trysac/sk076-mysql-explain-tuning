package mysqlexplaintuning_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	mx "github.com/Trysac/sk076-mysql-explain-tuning"
)

// All plans and queries below are inert samples, never executed.

func tab(typ, pk, key, rows, filtered, extra string) string {
	head := "| id | select_type | table | type | possible_keys | key | key_len | ref | rows | filtered | Extra |\n"
	row := fmt.Sprintf("| 1 | SIMPLE | t | %s | %s | %s | NULL | NULL | %s | %s | %s |\n", typ, pk, key, rows, filtered, extra)
	return head + row
}

func ruleIDs(t *testing.T, plan string) []string {
	t.Helper()
	rows, err := mx.ParsePlan([]byte(plan))
	if err != nil {
		t.Fatalf("ParsePlan: %v", err)
	}
	var ids []string
	for _, f := range mx.Analyze(rows, nil) {
		ids = append(ids, f.Rule)
	}
	return ids
}

func runCLI(files map[string]string, args ...string) (int, string, string) {
	read := func(name string) ([]byte, error) {
		if v, ok := files[name]; ok {
			return []byte(v), nil
		}
		return nil, os.ErrNotExist
	}
	var out, errb bytes.Buffer
	code := mx.Run(args, &out, &errb, read)
	return code, out.String(), errb.String()
}

func TestRulesPositiveAndNegative(t *testing.T) {
	cases := []struct {
		name string
		plan string
		want string
	}{
		{"R01 positive", tab("ALL", "NULL", "NULL", "1000000", "100.00", "Using where"), "SK076-R01"},
		{"R01 negative small table", tab("ALL", "NULL", "NULL", "100", "100.00", ""), ""},
		{"R01 negative indexed", tab("ref", "idx", "idx", "1000000", "100.00", ""), ""},
		{"R02 positive", tab("ref", "idx", "idx", "10", "100.00", "Using where; Using filesort"), "SK076-R02"},
		{"R02 negative", tab("ref", "idx", "idx", "10", "100.00", "Using where"), ""},
		{"R03 positive", tab("ref", "idx", "idx", "10", "100.00", "Using temporary"), "SK076-R03"},
		{"R03 negative", tab("ref", "idx", "idx", "10", "100.00", "Using index"), ""},
		{"R04 positive", tab("ALL", "idx_a,idx_b", "NULL", "10", "100.00", ""), "SK076-R04"},
		{"R04 negative no possible keys", tab("ALL", "NULL", "NULL", "10", "100.00", ""), ""},
		{"R05 positive", tab("ref", "idx", "idx", "5000", "5.00", ""), "SK076-R05"},
		{"R05 negative few rows", tab("ref", "idx", "idx", "500", "5.00", ""), ""},
		{"R05 negative high filtered", tab("ref", "idx", "idx", "5000", "50.00", ""), ""},
		{"R06 positive", tab("ALL", "NULL", "NULL", "10", "100.00", "Using where; Using join buffer (hash join)"), "SK076-R06"},
		{"R06 negative", tab("ALL", "NULL", "NULL", "10", "100.00", "Using where"), ""},
		{"optimal plan", tab("const", "PRIMARY", "PRIMARY", "1", "100.00", ""), ""},
		{"all together", tab("ALL", "idx", "NULL", "20000", "1.00", "Using temporary; Using filesort; Using join buffer"), "SK076-R01,SK076-R02,SK076-R03,SK076-R04,SK076-R05,SK076-R06"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(ruleIDs(t, c.plan), ",")
			if got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestTabSeparatedAndNoise(t *testing.T) {
	plan := "id\tselect_type\ttable\ttype\tpossible_keys\tkey\trows\tfiltered\tExtra\n1\tSIMPLE\tt\tALL\tNULL\tNULL\t20000\t100.00\tUsing where\n"
	if got := strings.Join(ruleIDs(t, plan), ","); got != "SK076-R01" {
		t.Fatalf("tab-separated: %q", got)
	}
	noisy := "mysql> explain select 1;\n" + tab("ALL", "NULL", "NULL", "20000", "abc", "") + "1 row in set (0.00 sec)\n"
	if got := strings.Join(ruleIDs(t, noisy), ","); got != "SK076-R01" {
		t.Fatalf("noisy: %q", got)
	}
}

func TestJSONShapes(t *testing.T) {
	cases := []struct {
		name string
		plan string
		want string
	}{
		{"nested loop", `{"query_block":{"nested_loop":[{"table":{"table_name":"a","access_type":"ALL","rows":50000}},{"table":{"table_name":"b","access_type":"ref","key":"k","possible_keys":["k"],"using_join_buffer":"hash join","using_filesort":true,"filtered":10,"rows_examined_per_scan":5000}}]}}`, "SK076-R01,SK076-R02,SK076-R05,SK076-R06"},
		{"filesort applies once", `{"query_block":{"ordering_operation":{"using_filesort":true,"nested_loop":[{"table":{"table_name":"a","access_type":"ref","key":"k","possible_keys":["k"],"rows_examined_per_scan":1}},{"table":{"table_name":"b","access_type":"ref","key":"k","possible_keys":["k"],"rows_examined_per_scan":1}}]}}}`, "SK076-R02"},
		{"grouping temporary", `{"query_block":{"grouping_operation":{"using_temporary_table":true,"table":{"table_name":"g","access_type":"index","key":"k","possible_keys":["k"]}}}}`, "SK076-R03"},
		{"flag without table does not leak", `{"a":{"using_filesort":true},"b":{"table":{"table_name":"z","access_type":"ref"}}}`, ""},
		{"bad numbers fall back", `{"table_name":"z","access_type":"ALL","rows_examined_per_scan":true,"filtered":"x","possible_keys":[1,""]}`, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(ruleIDs(t, c.plan), ",")
			if got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
	rows, _ := mx.ParsePlan([]byte(cases[1].plan))
	fs := mx.Analyze(rows, nil)
	if len(fs) != 1 || fs[0].Table != "a" {
		t.Fatalf("filesort should land on the first table: %+v", fs)
	}
}

func TestParsePlanErrors(t *testing.T) {
	size := mx.MaxPlanBytes + 1
	big := strings.Repeat("x", size)
	deep := strings.Repeat("[", 100) + strings.Repeat("]", 100)
	many := "[" + strings.TrimSuffix(strings.Repeat(`{"table_name":"t"},`, 1001), ",") + "]"
	cases := []struct {
		name string
		text string
		code string
	}{
		{"empty", "  \n", mx.CodeInvalidPlan},
		{"too large", big, mx.CodeTooLarge},
		{"bad json", "{", mx.CodeInvalidPlan},
		{"missing columns", "| a | b |\n| 1 | 2 |", mx.CodeInvalidPlan},
		{"no tables in json", "{}", mx.CodeInvalidPlan},
		{"only NULL table rows", "| id | table | type |\n| 1 | NULL | NULL |", mx.CodeInvalidPlan},
		{"too deep", deep, mx.CodeTooDeep},
		{"too many json tables", many, mx.CodeTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := mx.ParsePlan([]byte(c.text))
			var e *mx.Error
			if !errors.As(err, &e) || e.Code != c.code {
				t.Fatalf("got %v want code %s", err, c.code)
			}
			if len(e.Message) > 200 || !strings.HasPrefix(e.Error(), c.code+": ") {
				t.Fatalf("bad error text %q", e.Error())
			}
		})
	}
	row := "| 1 | t | ALL |\n"
	head := "| id | table | type |\n"
	tables := head + strings.Repeat(row, 1001)
	if _, err := mx.ParsePlan([]byte(tables)); err == nil {
		t.Fatal("expected too many table rows error")
	}
}

func TestFixturesAgree(t *testing.T) {
	jsonData, err := os.ReadFile("testdata/full_scan.json")
	if err != nil {
		t.Fatal(err)
	}
	textData, err := os.ReadFile("testdata/full_scan.txt")
	if err != nil {
		t.Fatal(err)
	}
	fromJSON, err := mx.ParsePlan(jsonData)
	if err != nil {
		t.Fatal(err)
	}
	fromText, err := mx.ParsePlan(textData)
	if err != nil {
		t.Fatal(err)
	}
	a := mx.Analyze(fromJSON, nil)
	b := mx.Analyze(fromText, nil)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("formats disagree:\n%+v\n%+v", a, b)
	}
	var ids []string
	for _, f := range a {
		ids = append(ids, f.Rule)
	}
	if got := strings.Join(ids, ","); got != "SK076-R01,SK076-R02,SK076-R03,SK076-R04,SK076-R05" {
		t.Fatalf("rules: %s", got)
	}
}

func TestRunEndToEnd(t *testing.T) {
	var out, errb bytes.Buffer
	code := mx.Run([]string{"check", "testdata/optimal.json"}, &out, &errb, os.ReadFile)
	if code != 0 || !strings.Contains(out.String(), `"count": 0`) {
		t.Fatalf("optimal: %d %s %s", code, out.String(), errb.String())
	}
	out.Reset()
	code = mx.Run([]string{"check", "testdata/full_scan.json", "--query", "testdata/query.sql", "--format", "md"}, &out, &errb, os.ReadFile)
	want := "CREATE INDEX idx_orders_status_created_at ON orders (status, created_at);"
	if code != 1 || !strings.Contains(out.String(), want) || !strings.Contains(out.String(), "## Table `orders`") {
		t.Fatalf("full scan: %d %s", code, out.String())
	}
	first, _ := os.ReadFile("testdata/full_scan.txt")
	files := map[string]string{"p": string(first)}
	c1, o1, _ := runCLI(files, "check", "p", "--format=json")
	c2, o2, _ := runCLI(files, "check", "p", "--format=json")
	if c1 != 1 || c1 != c2 || o1 != o2 {
		t.Fatal("output must be byte-identical across runs")
	}
	var rep mx.Report
	if err := json.Unmarshal([]byte(o1), &rep); err != nil || rep.Count != 5 || len(rep.Findings) != 5 {
		t.Fatalf("report: %v %+v", err, rep)
	}
}

func TestRunUsageErrors(t *testing.T) {
	files := map[string]string{"p": tab("ALL", "NULL", "NULL", "10", "100.00", ""), "bad": "{", "q": "SELECT 1", "empty": " "}
	long := "--" + strings.Repeat("z", 300)
	cases := [][]string{
		{},
		{"explode"},
		{"check"},
		{"check", "p", "--bogus"},
		{"check", "p", "--format"},
		{"check", "p", "--query"},
		{"check", "p", "--format", "xml"},
		{"check", "p", "p"},
		{"check", "missing"},
		{"check", "p", "--query", "missing"},
		{"check", "bad"},
		{"check", "p", "--query", "empty"},
		{"check", "p", long},
	}
	for _, args := range cases {
		code, out, errb := runCLI(files, args...)
		if code != 2 || out != "" || errb == "" {
			t.Fatalf("%v: code %d out %q err %q", args, code, out, errb)
		}
		if len(errb) > 260 {
			t.Fatalf("error output too long: %d", len(errb))
		}
	}
	code, out, _ := runCLI(files, "--help")
	if code != 0 || !strings.Contains(out, "mysqlexplain check") {
		t.Fatalf("help: %d %q", code, out)
	}
	files["p2"] = tab("ALL", "idx", "NULL", "10", "100.00", "")
	code, out, _ = runCLI(files, "check", "p2", "--query=q", "--format=md")
	if code != 1 || !strings.Contains(out, "SK076-R04") {
		t.Fatalf("inline flags: %d %q", code, out)
	}
}

func TestRender(t *testing.T) {
	out, err := mx.Render(nil, "json")
	if err != nil || !strings.Contains(out, `"findings": []`) {
		t.Fatalf("empty json: %v %q", err, out)
	}
	out, err = mx.Render(nil, "md")
	if err != nil || !strings.Contains(out, "No findings.") {
		t.Fatalf("empty md: %v %q", err, out)
	}
	if _, err = mx.Render(nil, "xml"); err == nil {
		t.Fatal("expected format error")
	}
}

func TestParseQueryAndIndexColumns(t *testing.T) {
	join := "SELECT * FROM orders o JOIN users u ON u.id = o.user_id WHERE o.status = 'x' AND u.country IN ('a') AND o.created_at >= '2024' ORDER BY o.id DESC"
	q, err := mx.ParseQuery(join)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(q.IndexColumns("o", false), ","); got != "status,created_at" {
		t.Fatalf("orders: %s", got)
	}
	if got := strings.Join(q.IndexColumns("u", true), ","); got != "country" {
		t.Fatalf("users: %s", got)
	}
	cases := []struct {
		name  string
		query string
		want  string
	}{
		{"comments and strings", "-- c\nSELECT a FROM t /* x */ WHERE a = 1 AND b = 'it''s' ORDER BY b", "a,b"},
		{"order appended", "SELECT * FROM t WHERE a = 1 ORDER BY b", "a,b"},
		{"order function ignored", "SELECT * FROM t WHERE a = 1 ORDER BY RAND()", "a"},
		{"order unknown qualifier", "SELECT * FROM t WHERE a = 1 ORDER BY zz.c", "a"},
		{"order only", "SELECT * FROM t ORDER BY b DESC, c", "b,c"},
		{"no limit leak", "SELECT * FROM t WHERE a = 1 LIMIT 5", "a"},
		{"keyword columns skipped", "SELECT * FROM `t` WHERE a IS NULL AND NOT b IN (1)", "b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q, err := mx.ParseQuery(c.query)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(q.IndexColumns("t", true), ","); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
	multi, _ := mx.ParseQuery("SELECT * FROM a JOIN b ON a.x = b.x WHERE y = 1")
	if cols := multi.IndexColumns("a", true); len(cols) != 0 {
		t.Fatalf("ambiguous column must be ignored: %v", cols)
	}
	mixed, _ := mx.ParseQuery("SELECT * FROM a JOIN b ON a.x = b.x WHERE a.y = 1 ORDER BY b.z")
	if got := strings.Join(mixed.IndexColumns("a", true), ","); got != "y" {
		t.Fatalf("order on other table: %s", got)
	}
}

func TestParseQueryErrors(t *testing.T) {
	size := mx.MaxQueryBytes + 1
	for _, sql := range []string{"   ", "/* only a comment */", strings.Repeat("a", size)} {
		_, err := mx.ParseQuery(sql)
		var e *mx.Error
		if !errors.As(err, &e) || (e.Code != mx.CodeInvalidQuery && e.Code != mx.CodeTooLarge) {
			t.Fatalf("expected typed error, got %v", err)
		}
	}
}

func TestSuggestions(t *testing.T) {
	plan := []mx.Access{{Table: "orders", Type: "ALL", Rows: 50000, Filtered: 100, Filesort: true}}
	q, _ := mx.ParseQuery("SELECT * FROM orders WHERE status = 'paid' ORDER BY created_at")
	fs := mx.Analyze(plan, q)
	if len(fs) != 2 {
		t.Fatalf("findings: %+v", fs)
	}
	if fs[0].Suggestion != "CREATE INDEX idx_orders_status ON orders (status);" {
		t.Fatalf("R01 suggestion: %s", fs[0].Suggestion)
	}
	if fs[1].Suggestion != "CREATE INDEX idx_orders_status_created_at ON orders (status, created_at);" {
		t.Fatalf("R02 suggestion: %s", fs[1].Suggestion)
	}
	none := mx.Analyze(plan, nil)
	if !strings.Contains(none[0].Suggestion, "--query") {
		t.Fatalf("generic suggestion: %s", none[0].Suggestion)
	}
	other := mx.Analyze([]mx.Access{{Table: "unknown", Type: "ALL", Rows: 50000, Filtered: 100}}, q)
	if strings.HasPrefix(other[0].Suggestion, "CREATE INDEX") {
		t.Fatal("unknown table must get the generic suggestion")
	}
	longQ, _ := mx.ParseQuery("SELECT * FROM t WHERE " + strings.Repeat("c", 70) + " = 1")
	long := mx.Analyze([]mx.Access{{Table: "t", Type: "ALL", Rows: 50000, Filtered: 100}}, longQ)
	if name := strings.Fields(long[0].Suggestion)[2]; len(name) > 64 {
		t.Fatalf("index name too long: %d", len(name))
	}
}
