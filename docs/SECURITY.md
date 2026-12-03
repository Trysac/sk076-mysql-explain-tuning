# Security notes

## Threat model

`github.com/Trysac/sk076-mysql-explain-tuning` is a pure library without I/O. It executes no SQL, makes no network calls and reads no environment variables. The analysed plan is treated as data only.

Defended:

- **Untrusted input size and nesting**: plans are limited to 4 MiB, queries to 1 MiB, JSON depth to 64 and table accesses to 1000. Inputs beyond these limits return an error.
- **Hostile strings**: callers may pass malformed input. The parser validates it and returns explicit errors; it does not panic.
- **Supply chain**: standard library only, `go.sum` verification, `govulncheck` in the local gates.
- **Leaked secrets**: `gitleaks` runs in the local gates; `.env` files are git-ignored.
- **Inert samples**: insecure or vulnerable samples in fixtures, examples and test cases are inert data, never executed.

Not defended:

- Heuristic accuracy: row thresholds and query parsing are approximations, so findings can be wrong or incomplete. Validate every change with a fresh EXPLAIN from your own server.
- Server-side risks: the tool never connects to a database, so it cannot detect live permission or data issues.
- Malicious suggestions applied without review: generated `CREATE INDEX` statements are text for the user to review, not executed by the tool.

## Publishing

Releases are git tags served through the Go module proxy and checksum database. No registry token is stored in the repository.

To report a vulnerability, see [SECURITY.md](../SECURITY.md).
