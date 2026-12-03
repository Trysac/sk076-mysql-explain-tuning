# Testing

## Running

```sh
go test -cover ./...      # tests with coverage summary
sh scripts/check.sh       # every local gate
```

## Policy

- Tests are deterministic: no network, no wall clock, no environment reads, no dependence on test order.
- Every rule (SK076-R01 to R06) has at least one positive and one negative fixture case in unit and end-to-end tests.
- Output is checked for byte-identical results across two runs on the same input.
- Each bug fix starts with a failing test that reproduces it.
- Fixtures that carry a build or tool configuration file name are stored with a `.txt` suffix and restored in a temporary copy before the test runs.

## Existing tests

- Unit tests of the parser and rules sit next to the files they test (`<file>_test.go`).
- End-to-end tests run the `mysqlexplain` CLI against fixture plans under `testdata/` and check exit codes 0, 1 and 2 and both output formats.
- Runnable `Example` functions document the public API and are verified by `go test` through their `// Output:` comments.

## Layout

`<file>_test.go` sits next to the file it tests. Fixtures and golden files go in `testdata/`.
