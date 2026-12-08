# Clean-code fixes

Scope: implement the four fixes requested in the conversation. Keep MCP tool
names, argument schemas, result shapes, source ordering, and read-only settings.
Use Go and Python standard libraries; no new dependencies or live provider calls.
The source snapshot is backed up outside this workspace before editing.

- [x] HTTP errors: add a fake-server regression that echoes the request URL for
  error statuses. Observe failure, remove raw response text from errors, rerun
  the search tests. Keep useful status-specific messages.
- [x] Scraper errors: add tests for a missing executable, canceled/deadline
  contexts, stderr, and a failed process with valid JSON output. Observe failures,
  preserve process errors and context identity, then rerun the search tests.
- [x] MCP handlers: add in-memory protocol characterization tests for defaults,
  source normalization, invalid sources, single-source tools, partial and complete
  failures. Extract named handlers into tools.go; keep registration declarative
  and share single-source outcome handling. Run all Go tests after extraction.
- [x] Smoke tools: test a shared stdio client against a fake local subprocess:
  handshake, notification handling, protocol errors, EOF, malformed JSON,
  response deadlines, stderr draining, and cleanup after exceptions/timeouts.
  Implement tools/mcp_client.py and use it in both scripts with argparse paths.
  Run Python unittest discovery. Document commands in README.md.
- [x] Final: run Go tests with coverage, vet, formatting, build; Python tests and
  syntax checks. Review the whole change and rebuild the executable.

Review focus: no provider body in errors; no lost process failures; no real
credentials or network in tests; bounded smoke response waits; no abandoned
processes or pipe-reader threads. Inline implementation; one independent review
after the fixes, as required by the code-review skill.

Final review found additional credential echoes through malformed redirects and
JSON decoding errors, plus inherited pipe handles defeating both Go cancellation
and Python cleanup. All were reproduced by failing local regression tests and
fixed. HTTP errors now use controlled messages throughout, Go Cmd.WaitDelay bounds
pipe drainage, and Python uses nonblocking pipes without reader threads.

Implementation decision: the Windows smoke client requires Python 3.12+ for
nonblocking pipe support; the installed interpreter is 3.13.12. No runtime server
or JobSpy Python version requirement changed. No dependencies were added.

Verification: Go suite passed (main 81.4%, search 68.8%, keystore 64.7% coverage),
12 Python tests passed, vet/build/format/syntax checks passed. The rebuilt
executable passed an isolated setup smoke check without live provider calls.
