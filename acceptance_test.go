package mysqlexplaintuning_test

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	mx "github.com/Trysac/sk076-mysql-explain-tuning"
)

const skillDescription = `description: "Interpret exported MySQL/MariaDB EXPLAIN output (tabular or JSON): full scans, filesort, temporary tables, poor key use; propose indexes and rewrites. Offline. Use when a MySQL or MariaDB query is slow and its EXPLAIN output is available."`

func TestFormatMdFlag(t *testing.T) {
	files := map[string]string{"p": tab("ALL", "NULL", "NULL", "1000000", "100.00", "")}
	code, out, _ := runCLI(files, "check", "p", "--format", "md")
	if code != 1 || !strings.Contains(out, "SK076-R01") {
		t.Fatalf("--format md: code=%d out=%q", code, out)
	}
}

func TestLiteSkillDoesNotPointToPaidPack(t *testing.T) {
	skill, err := os.ReadFile("skill/mysql-explain-tuning/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, lit := range []string{"pro/mysql-explain-tuning/", "templates/report.md", "pro/listing.md"} {
		if strings.Contains(string(skill), lit) {
			t.Errorf("lite SKILL.md must not mention %s", lit)
		}
	}
}

func TestSkillAndDocs(t *testing.T) {
	skill, err := os.ReadFile("skill/mysql-explain-tuning/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(skill), "\nname: mysql-explain-tuning\n") {
		t.Error("SKILL.md lacks the name line")
	}
	if !strings.Contains(string(skill), "\n"+skillDescription+"\n") {
		t.Error("SKILL.md description is not the verbatim SKILL DESCRIPTION")
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"## Install", "## Usage", "## Exit codes"} {
		if !strings.Contains(string(readme), h) {
			t.Errorf("README.md lacks %s", h)
		}
	}
	for _, f := range []string{"docs/usage.md", "docs/rules.md"} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func jsonRules(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(ruleIDs(t, string(data)), ",")
}

func TestMariaDBJSON(t *testing.T) {
	cases := []struct{ file, want string }{
		{"testdata/mariadb_sort.json", "SK076-R01,SK076-R02,SK076-R03"},
		{"testdata/mariadb_ok.json", ""},
		{"testdata/mariadb_bnl.json", "SK076-R06"},
		{"testdata/keyless.json", "SK076-R04,SK076-R05"},
	}
	for _, c := range cases {
		if got := jsonRules(t, c.file); got != c.want {
			t.Errorf("%s: got %q want %q", c.file, got, c.want)
		}
	}
}

func runAwk(t *testing.T, args ...string) (int, string) {
	t.Helper()
	path, err := exec.LookPath("awk")
	if err != nil {
		t.Skip("awk not available")
	}
	cmd := exec.Command(path, args...)
	out, runErr := cmd.Output()
	code := 0
	if runErr != nil {
		var ee *exec.ExitError
		if !errors.As(runErr, &ee) {
			t.Fatal(runErr)
		}
		code = ee.ExitCode()
	}
	return code, string(out)
}

func TestLiteAwkScript(t *testing.T) {
	script := "skill/mysql-explain-tuning/scripts/explain-lite.awk"
	code, out := runAwk(t, "-f", script, "testdata/full_scan.txt")
	if code != 1 {
		t.Fatalf("table positive: code=%d out=%q", code, out)
	}
	for _, r := range []string{"SK076-R01", "SK076-R02", "SK076-R03"} {
		if !strings.Contains(out, "testdata/full_scan.txt:4: "+r) {
			t.Errorf("missing %s in %q", r, out)
		}
	}
	code, out = runAwk(t, "-f", script, "testdata/mariadb_sort.json")
	if code != 1 || !strings.Contains(out, "SK076-R02") || !strings.Contains(out, "SK076-R03") {
		t.Fatalf("mariadb positive: code=%d out=%q", code, out)
	}
	code, out = runAwk(t, "-f", script, "testdata/full_scan.json")
	if code != 1 || !strings.Contains(out, "SK076-R01") {
		t.Fatalf("json positive: code=%d out=%q", code, out)
	}
	code, out = runAwk(t, "-f", script, "testdata/optimal.json")
	if code != 0 || out != "" {
		t.Fatalf("negative: code=%d out=%q", code, out)
	}
	code, out = runAwk(t, "-f", script, "testdata/mariadb_ok.json")
	if code != 0 || out != "" {
		t.Fatalf("mariadb negative: code=%d out=%q", code, out)
	}
	if code, _ = runAwk(t, "-f", script); code != 2 {
		t.Fatalf("usage error: code=%d", code)
	}
}

func TestParsePlanErrorCode(t *testing.T) {
	_, err := mx.ParsePlan([]byte(""))
	var e *mx.Error
	if !errors.As(err, &e) || e.Code != mx.CodeInvalidPlan {
		t.Fatalf("got %v", err)
	}
}
