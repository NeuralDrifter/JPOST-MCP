# Local HTTP transport and Adzuna credential setup

Add URL-based MCP connections for local desktop clients while preserving Muse's
existing stdio-over-SSH launch command. Add optional Adzuna setup backed by the
user's OS credential store rather than reading API keys from settings JSON.

## Approach

Keep the existing official Go MCP SDK and share the same server definition and
four tools between transports. Use Streamable HTTP at `/mcp`, with legacy SSE at
`/sse` and `/messages` for older desktop clients. A separate HTTP bridge would add
another program to install and maintain; replacing stdio would break Muse.

## Behavior

- No arguments, or `--transport stdio`: existing stdio behavior, no listener,
  and only protocol messages on stdout.
- `--transport http`: listen at `127.0.0.1:8787`, serve `/mcp` and legacy SSE.
- `--listen` selects a different loopback address or port in HTTP mode.
- Reject non-loopback bindings. Remote hosting and OAuth are outside this change.
- Reject foreign browser origins and unexpected hosts; preserve SDK protections.
- Optional `JPOST_HTTP_TOKEN` requires a bearer token on HTTP requests only.
- Stop HTTP connections and sessions on process cancellation.
- Search behavior, tool names, arguments, and results stay unchanged.

## Adzuna credentials

- `adzuna setup` prompts for the app ID and hides API-key input in the terminal.
- Store the app ID and key together as one credential under service `JPOST-MCP`,
  account `adzuna`, using Windows Credential Manager, macOS Keychain, or Linux
  Secret Service through the established `zalando/go-keyring` library.
- `adzuna import` explicitly copies the pair from existing J-POST settings to
  the credential store. Do not edit or remove the original settings file.
- `adzuna remove` deletes only this application's Adzuna credential.
- Search tools read credentials from the credential store only. Missing or
  locked credentials affect Adzuna, not JobSpy. `check_setup` reports status
  without key values. The Python path may still come from J-POST settings.
- Never accept keys as CLI arguments or MCP tool arguments. No plaintext
  fallback. Terminal input uses `golang.org/x/term` to suppress key echo.
- Credentials belong to the OS user running the server, including SSH launches.
- Add credential-store tests using a fake backend; any native roundtrip uses a
  uniquely named dummy entry and removes only that entry afterward.

## Validation

Test SDK-client initialization, listing all tools and calling a tool over HTTP
and SSE. Exercise the unchanged stdio launch over actual process pipes. Test
configuration errors, loopback-only binding, invalid origins, bearer-token
rejection and acceptance, and shutdown. Use local fixtures and fake credentials.
Test credential save/read/delete/import, invalid input, unavailable keychain,
redacted errors, and JobSpy independence. Run Go tests, vet, build, and existing
Python tests; update README with both transports and credential commands.
