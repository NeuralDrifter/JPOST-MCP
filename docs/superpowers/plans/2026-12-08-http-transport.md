# HTTP Transport and Credential Setup Implementation Plan

Status: implemented and verified. Full Go and Python suites passed; Go vet,
Windows build and Linux/macOS cross-builds passed. Windows native credential
roundtrip and interactive Ctrl+C/console restoration checks passed. Independent
review findings were reproduced with failing tests and fixed before publication.

> **For agentic workers:** Use superpowers:executing-plans to implement these tasks inline.

**Goal:** Support local HTTP MCP clients and OS credential setup without changing Muse's stdio launch.

**Architecture:** Reuse the existing MCP SDK and tool registration. Keep transport
selection in a small CLI module, HTTP routing/protection/lifecycle in a separate
module, and search behavior untouched.

**Tech Stack:** Go 1.26, existing MCP Go SDK v1.8.0, `zalando/go-keyring`, `golang.org/x/term`.

**Spec:** `docs/superpowers/specs/2026-12-08-http-transport-design.md`.

## Global Constraints

- Default/no-argument mode remains stdio; stdout contains protocol messages only.
- HTTP defaults to `127.0.0.1:8787`; refuse non-loopback listeners.
- Share all four existing tools, schemas, and result behavior.
- No external provider calls, remote hosting, OAuth, or plaintext credential fallback.

## Review Focus

- Unknown flags and positional arguments fail before starting any transport.
- IPv6 and localhost addresses receive the same loopback restrictions.
- Browser-origin checks cover SSE GET as well as HTTP POST requests.
- Cancellation closes active SSE connections and idle MCP sessions.
- HTTP token settings never affect stdio or appear in errors/logs.

## Task 1: Transport selection

Files: modify `main.go`; create `cli.go` and `cli_test.go`.

Interfaces: `parseOptions(args []string) (serverOptions, error)`,
`runCommand(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) error`.

- [x] Add failing table tests for default/explicit stdio, HTTP selection, loopback
  listener addresses, invalid transport/address/flags/positional arguments, help.
- [x] Observe missing feature failures with `go test . -run 'TestOptions|TestCommand'`.
- [x] Implement flag parsing and CLI dispatch; extract shared `newMCPServer()`.
- [x] Run focused tests and existing Go suite; record the result.

## Task 2: HTTP and SSE endpoints

Files: create `http.go`, `http_test.go`; wire CLI HTTP dispatch.

Interfaces: `newHTTPHandler(token string) http.Handler`,
`serveHTTP(ctx context.Context, listener net.Listener, token string) error`.

- [x] Add failing SDK client tests for Streamable HTTP and legacy SSE: tool list,
  fake Adzuna call, check_setup, independent sessions, graceful shutdown.
- [x] Add rejection tests for foreign origins and hosts, invalid tokens, oversized
  bodies, unknown routes, and token non-disclosure. Include GET/POST cases.
- [x] Implement SDK handlers at `/mcp`, `/sse`, `/messages`; wrap shared protections,
  enforce optional bearer token, and bound request sizes/timeouts.
- [x] Ensure context cancellation terminates active HTTP/MCP sessions and returns.
- [x] Run `go test ./... -count=1` and fix any regressions.

## Task 3: OS credential storage and setup commands

Files: modify `internal/keystore/keystore.go`, tests, `tools.go`, `main_test.go`;
create credential backend and setup command modules and their tests.

- [x] Test save/load/delete with a fake credential backend; store the Adzuna pair
  atomically as one entry, reject empty values, and redact backend errors.
- [x] Make settings JSON provide Python configuration only. Test Adzuna ignores
  plaintext credentials while JobSpy works without an available keychain.
- [x] Add `adzuna setup`, `adzuna import`, `adzuna remove` commands with hidden
  terminal key entry, no secret-bearing CLI flags and no MCP write tools.
- [x] Test explicit import leaves legacy settings bytes unchanged and handles
  missing/invalid credentials without writing a partial entry.
- [x] Test setup report redaction, missing credentials, keychain access failures,
  and all existing MCP behavior against the injected fake credential backend.
- [x] Run Go suite and build; verify a native dummy credential roundtrip on Windows.

## Task 4: Compatibility, documentation, publication

Files: modify `README.md`; add actual executable stdio smoke regression if needed.

- [x] Test the built executable over pipes with no arguments and explicit stdio;
  assert initialization, four tools and a fixture-backed call, no stdout noise.
- [x] Document both connection modes, HTTP endpoints, loopback restriction, token
  option, unchanged SSH command and OS credential setup in the concise README style.
- [x] Run Go tests, vet, build and existing Python tests; review formatting/diff.
- [x] Request independent review, resolve material findings, recheck changed paths.
- [x] Scan tracked publication files for credentials, commit and push; verify remote
  head and clean local status.
