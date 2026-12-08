# JPOST-MCP

A job search MCP server for AI assistants. It searches Adzuna, Indeed, LinkedIn, and ZipRecruiter and returns job details and links.

This started as the search part of J-POST, separated into a small Go application for use with Muse. You can connect over stdio or local HTTP. Muse can keep launching it over SSH as before.

## Setup

You need Go 1.26 or newer to build it. Adzuna searches need an Adzuna app ID and key. The other boards use Python with JobSpy installed.

```powershell
git clone https://github.com/NeuralDrifter/JPOST-MCP.git
cd JPOST-MCP
go build -o jpost-standalone.exe .
```

The examples below use Windows paths.

### JobSpy

Create a Python environment in the project folder and install JobSpy:

```powershell
python -m venv venv
.\venv\Scripts\python.exe -m pip install python-jobspy
```

The server looks for a `venv` beside the executable or in its working directory. To use an existing environment, set `JPOST_VENV_DIR` to its folder, or `JPOST_PYTHON` to its Python executable.

### Adzuna

Adzuna is optional. To use it, run this once from a terminal:

```powershell
.\jpost-standalone.exe adzuna setup
```

Enter your Adzuna app ID and API key when prompted. Input is hidden. Both are saved together in Windows Credential Manager, macOS Keychain, or Linux Secret Service, depending on your OS. Linux needs an unlocked Secret Service keyring.

If you already have credentials saved by J-POST, you can import them instead:

```powershell
.\jpost-standalone.exe adzuna import
```

This copies them from `%USERPROFILE%\.jobtrack\settings.json` into the OS credential store. The original file is left unchanged. `JOBTRACK_DATA_DIR` can point to another settings folder. Searches read Adzuna credentials from the OS store, with no plaintext fallback.

To remove this app's saved credentials, run `jpost-standalone.exe adzuna remove`. Run setup and the server as the same OS user. For setup over SSH, use an interactive terminal (`ssh -t`).

Adzuna currently searches US listings. The JobSpy boards work without Adzuna credentials.

## Connect it to your assistant

### Stdio (including Muse over SSH)

Running the executable with no arguments starts stdio. You can also pass `--transport stdio`. It does not open a network port.

Add this entry to your client's MCP configuration, replacing the path with your build's location. The surrounding format depends on the client.

```json
{
  "mcpServers": {
    "jpost": {
      "command": "C:\\path\\to\\JPOST-MCP\\jpost-standalone.exe",
      "args": []
    }
  }
}
```

Call `check_setup` first to check the credentials and Python installation. Then try a request like: "Find remote software developer jobs posted in the last 48 hours."

For Muse over SSH, keep the existing executable path and SSH command. No transport flags are needed. For example:

```text
ssh your-host C:\path\to\JPOST-MCP\jpost-standalone.exe
```

The credential store belongs to the user on the computer running the server.

### HTTP

For a local desktop client that connects to a URL, start the server separately:

```powershell
.\jpost-standalone.exe --transport http
```

Keep it running, then connect your client to `http://127.0.0.1:8787/mcp` using Streamable HTTP. Older SSE clients can use `http://127.0.0.1:8787/sse`; the server advertises the message endpoint automatically. `/messages` is also available as a POST alias for SSE sessions.

To use a different port:

```powershell
.\jpost-standalone.exe --transport http --listen 127.0.0.1:9000
```

HTTP only accepts loopback addresses, so it is reachable from this computer. It rejects foreign browser origins. If your client supports custom headers, you can set `JPOST_HTTP_TOKEN` before starting the server and send `Authorization: Bearer <your-token>` on every HTTP request. This token is separate from your Adzuna key and does not affect stdio.

Both transports expose the same tools. HTTP does not include remote hosting or OAuth login.

## Tools

| Tool | Description |
| --- | --- |
| `search_jobs` | Search multiple sources. Uses Adzuna and Indeed by default. |
| `search_adzuna` | Search Adzuna only. |
| `search_jobspy` | Search one board: `indeed`, `linkedin`, or `zip_recruiter`. |
| `check_setup` | Check the OS credential store and JobSpy availability without showing API keys. |

Searches accept a job title or keywords, a location, a remote filter, and a posting age limit. For example, these arguments work with `search_jobs`:

```json
{
  "term": "software developer",
  "location": "Des Moines, IA",
  "remote_only": true,
  "hours_old": 48,
  "sources": ["adzuna", "indeed"],
  "results_per_source": 10
}
```

Results include the title, company, location, description, posting date, link, and salary when available. If one source fails, results from the others are still returned along with the error.

Searches run live each time. Results are not cached or deduplicated. Job boards may rate-limit or block scraping, and a board search can take up to about 90 seconds. For Indeed, the remote filter takes priority over the posting age filter when both are set.

## Development

```powershell
go test ./...
go vet ./...
python -m unittest discover -s tools -p "test_*.py" -v
```

The tests use fake credentials and local fixtures. They do not call job providers.

The optional native credential-store test creates and removes a uniquely named dummy entry. Enable it with `JPOST_TEST_OS_KEYRING=1`; it does not use your saved Adzuna entry.

To check the built server over MCP without running a job search:

```powershell
python tools/smoke.py ./jpost-standalone.exe --no-live
```

The smoke scripts need Python 3.12 or newer on Windows.
