package mysqlexplaintuning

import (
	"fmt"
	"io"
	"strings"
)

// Usage is the command-line synopsis.
const Usage = "usage: mysqlexplain check FILE [--query FILE] [--format json|md]"

func usageErr(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "usage error: %s\n", msg)
	return 2
}

// Run executes the CLI and returns the exit code: 0 no findings, 1 findings, 2 usage error.
// File access goes through readFile so callers can inject it.
func Run(args []string, stdout, stderr io.Writer, readFile func(string) ([]byte, error)) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, Usage)
		return 2
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(stdout, Usage)
		return 0
	}
	if args[0] != "check" {
		return usageErr(stderr, "unknown command "+truncate(args[0], 60))
	}
	file, queryFile, format := "", "", "json"
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		switch {
		case arg == "--query" || arg == "--format":
			next := i + 1
			if next >= len(rest) {
				return usageErr(stderr, arg+" needs a value")
			}
			i = next
			if arg == "--query" {
				queryFile = rest[next]
			} else {
				format = rest[next]
			}
		case strings.HasPrefix(arg, "--query="):
			queryFile = strings.TrimPrefix(arg, "--query=")
		case strings.HasPrefix(arg, "--format="):
			format = strings.TrimPrefix(arg, "--format=")
		case strings.HasPrefix(arg, "-"):
			return usageErr(stderr, "unknown flag "+truncate(arg, 60))
		default:
			if file != "" {
				return usageErr(stderr, "only one plan file is accepted")
			}
			file = arg
		}
	}
	if file == "" {
		return usageErr(stderr, "missing plan file")
	}
	if format != "json" && format != "md" {
		return usageErr(stderr, "format must be json or md")
	}
	data, err := readFile(file)
	if err != nil {
		return usageErr(stderr, "cannot read the plan file")
	}
	plan, err := ParsePlan(data)
	if err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 2
	}
	var q *Query
	if queryFile != "" {
		sql, readErr := readFile(queryFile)
		if readErr != nil {
			return usageErr(stderr, "cannot read the query file")
		}
		parsed, parseErr := ParseQuery(string(sql))
		if parseErr != nil {
			fmt.Fprintf(stderr, "error: %s\n", parseErr)
			return 2
		}
		q = parsed
	}
	findings := Analyze(plan, q)
	out, err := Render(findings, format)
	if err != nil {
		return usageErr(stderr, "format must be json or md")
	}
	fmt.Fprint(stdout, out)
	if len(findings) > 0 {
		return 1
	}
	return 0
}
