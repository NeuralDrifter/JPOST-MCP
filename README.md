# JPOST-MCP — a lean job-search MCP server for Muse

A **new, standalone** application built for Muse, in the spirit of the
rag-lite simplification: it takes only the job-search half of Michael's
J-POST app and nothing else — no tracker, no pipeline, no interviews, no
resume tools, no UI. J-POST itself is **not modified**; the search code was
copied out of it.

Originally built and verified 2026-12-03. This repository contains the
standalone server source; build and deployment instructions appear below.

## Tools (MCP over stdio)

| Tool | What it does |
|---|---|
| `search_jobs` | Search several sources at once (any of `adzuna`, `indeed`, `linkedin`, `zip_recruiter`; default `adzuna` + `indeed`). Returns all postings plus a per-source error for any source that failed. |
| `search_adzuna` | Adzuna API search only, using the key stored in J-POST's settings. |
| `search_jobspy` | Scrape one board (`indeed`, `linkedin`, `zip_recruiter`) via JobSpy, the way J-POST's Discover page does. Can take up to ~90 s. |
| `check_setup` | Readiness report: Adzuna credentials present/absent, settings file path, JobSpy Python found, JobSpy import test. **Never returns key values.** |

Search arguments: `term`, `location`, `remote_only`, `results` /
`results_per_source`, `hours_old` (0 = no age limit). Results use J-POST's
`RawJob` shape (`title`, `company`, `location`, `min_amount`, `max_amount`,
`interval`, `description`, `date_posted`, `job_url`, `site`).

## What was copied from J-POST, and from where

J-POST is the original Go + Wails application (module `jobtrack`). Its source
was read without modifying it.

| Standalone file | J-POST origin | Notes |
|---|---|---|
| `internal/search/adzuna.go` | `internal/discover/adzuna.go` — `AdzunaSearch(ctx, appID, appKey, q, opts)` | Same endpoint (`api.adzuna.com/v1/api/jobs/us/search/1`), same params, same 50-result cap. Only changes: lean HTTP helper, inlined date trim. |
| `internal/search/jobspy.go` | `internal/discover/jobspy.go` — `RunJobSpy`, `CheckScraper`, `FindPython`, `parseScraperOutput` | Same flow: write embedded `scraper.py` to a temp file, run it under the JobSpy Python, parse the last stdout line as JSON. Python resolution keeps J-POST's order (Settings override → venv beside the exe → venv in cwd), plus one addition: a `JPOST_VENV_DIR` env var may name an existing venv to reuse (e.g. J-POST's own). |
| `internal/search/scraper.py` | `internal/discover/scraper.py` | **Byte-identical copy** (md5 `4a5f0819c04d709475de1ead1f0d6596`). Calls `jobspy.scrape_jobs` for one site; last stdout line is `{"jobs": [...]}` or `{"error": ...}`. |
| `internal/search/httpget.go` | pattern of `internal/httpapi/httpclient.go` | Lean GET-JSON helper keeping J-POST's rule: **a request URL never appears in an error**, because the Adzuna URL carries the key. |
| `internal/search/proc_windows.go` / `proc_other.go` | `internal/osproc` (`HideConsole`) | Stops console windows flashing up when Python runs on Windows. |
| `internal/keystore/keystore.go` | pattern of `internal/settings/settings.go` (`SettingsStore.Load`, `DefaultDataDir`) | See below. |
| `main.go` / `tools.go` | pattern of `internal/ai/aitask_mcp.go` | Same MCP idiom as J-POST's own task server: official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk v1.8.0`), `mcp.NewServer`, `AddTool` with explicit JSON schemas, `mcp.IOTransport` over stdin/stdout. Server identity: `jpost-standalone`, version `1`. Tool schemas and named handlers live in `tools.go`. |

Deliberately **not** copied: J-POST's result normalization/dedup
(`internal/discover/normalize.go`) and its posting DB — the standalone
returns raw per-source results and keeps no state. Also skipped, per
Michael's direction: every other API provider (USAJobs, Himalayas, Jobicy,
The Muse) — he has no API keys for them. Adzuna is the only keyed provider.

## How it reads the API key

Exactly the way J-POST does, minus the writing:

- J-POST stores all settings as JSON in `%USERPROFILE%\.jobtrack\settings.json`
  (data dir overridable with `JOBTRACK_DATA_DIR` — the standalone honours
  the same variable, so both programs always look in the same place).
- `internal/keystore.Load` opens that file **read-only** and decodes only
  three fields: `adzunaAppId`, `adzunaAppKey`, `pythonPath`. Everything else
  in the file is ignored.
- There is **no Save/write path anywhere in this codebase** — the keystore
  package has no write function at all, so the server cannot overwrite,
  rotate, or reformat Michael's stored keys, in tests or otherwise.
- Key values are passed straight into the Adzuna request and are never
  logged, never returned by any tool (`check_setup` reports only
  present/absent), and never appear in HTTP errors. The HTTP helper uses
  controlled messages instead of provider bodies, redirect/transport errors,
  or JSON decoder details that could echo credentials.
- A unit test (`TestLoadNeverModifiesTheFile`) pins the read-only behaviour,
  and the 2026-12-03 live test confirmed it in practice: the MD5 of the real
  `settings.json` was identical before and after the full build + live
  search test run.

Environment overrides (all optional): `JOBTRACK_DATA_DIR` (settings
location), `JPOST_PYTHON` (explicit Python path, beats the settings value),
`JPOST_VENV_DIR` (folder of an existing venv to reuse for JobSpy).

## Deployment on the PC, and reaching it over Tailscale

The server speaks MCP over **stdio** — no port, no listener, nothing exposed
on the network. The client launches the exe and talks over its stdin/stdout;
run under SSH, that stdio stream rides the existing Tailscale connection.

Clone and build the server (Go 1.26 or newer):

```
git clone https://github.com/NeuralDrifter/JPOST-MCP.git
cd JPOST-MCP
go build -o jpost-standalone.exe .
```

An MCP client can launch the executable directly, or use SSH to launch it
on another machine. Example SSH configuration; replace the host and paths
with your own:

```json
{
  "jpost": {
    "command": "ssh",
    "args": ["your-host", "C:\\path\\to\\JPOST-MCP\\jpost-standalone.exe"],
    "env": { "JPOST_VENV_DIR": "C:\\path\\to\\J-POST\\venv" }
  }
}
```

`JPOST_VENV_DIR` points the scraper at J-POST's existing venv so
no second Python environment has to be installed; alternatively run
`SetUpPython`-style venv creation beside the standalone exe later and drop
the variable.

Rebuild after changes: copy the changed sources over, then on the PC:

```
cd C:\path\to\JPOST-MCP
go build -o jpost-standalone.exe .
go test ./...
```

## Verification (2026-12-03, on the PC, Go 1.26.1)

- `go build ./...`, `go vet ./...` — clean.
- `go test ./...` — all pass: keystore load/present/read-only tests, Adzuna
  against a local fake server (fake credentials only), a test pinning that
  Adzuna errors never contain the key, and scraper-output parsing tests.
- Live smoke (`tools/smoke.py`, drives the real MCP protocol over stdio):
  handshake OK, 4 tools listed; `check_setup` reported Adzuna credentials
  **present**, JobSpy Python found (J-POST's venv), JobSpy import **ok**.
- Live `search_adzuna` ("software developer", Des Moines, IA): **success,
  3 results** returned with the stored key (single read-only call).
- Live `search_jobspy` (indeed, same query): **success, 3 results** in ~6 s.
- `settings.json` MD5 unchanged across the whole run.

## Development checks

From the project directory:

```powershell
go test ./... -count=1 -cover
go vet ./...
go build -o jpost-standalone.exe .
python -m unittest discover -s tools -p "test_*.py" -v
```

The automated tests use temporary settings, fake credentials, local HTTP servers,
and local subprocess fixtures. They do not need provider access or JobSpy.
They cover MCP defaults, invalid sources, partial and complete search failures,
credential-safe HTTP errors, scraper process errors, and smoke-client deadlines
and cleanup.

Both smoke commands accept the executable path and an optional response deadline.
On Windows, use Python 3.12 or newer for nonblocking pipe support
([Python documentation](https://docs.python.org/3/library/os.html#os.set_blocking));
this machine was verified with Python 3.13:

```powershell
python tools/smoke.py ./jpost-standalone.exe --no-live --timeout 120
python tools/smoke.py ./jpost-standalone.exe --timeout 120
python tools/jobspy_smoke.py ./jpost-standalone.exe --timeout 120
```

The first command checks setup, including a JobSpy import check, without querying
a provider. The other two perform a small live Adzuna or Indeed search. Both use
`tools/mcp_client.py`, which polls stdout and stderr without blocking reader
threads, applies one deadline per response even when notifications arrive, and
closes the server on exceptions or timeouts. A server that ignores stdin closing
is terminated, then killed if necessary. Inherited pipe handles cannot hold up
client shutdown; the Go scraper also bounds its pipe-drain wait after cancellation.

HTTP failures return controlled source/status messages rather than provider
response bodies, which could echo credentials. Scraper failures retain the process
error and the last stderr line; cancellation and deadlines remain identifiable
with Go's `errors.Is`.

## What remains

- Register the connector on the Muse side (custom connector doc + the SSH
  MCP config above) so Muse can call the tools without manual SSH — the
  server itself is ready for it.
- Decide whether JobSpy gets its own venv beside the standalone exe
  (dropping the `JPOST_VENV_DIR` dependency on J-POST's folder) — only
  needed if J-POST's venv ever moves.
- LinkedIn and ZipRecruiter scraping use the same code path as the verified
  Indeed scrape but were not live-tested (JobSpy boards can rate-limit or
  block; J-POST has the same caveat).
- No caching: J-POST reuses search results for 12 h via its DB; the
  standalone searches live every call. Add a small on-disk cache only if
  repeated identical searches become a problem.
