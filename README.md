# JPOST-MCP

A job search MCP server for AI assistants. It searches Adzuna, Indeed, LinkedIn, and ZipRecruiter and returns job details and links.

This started as the search part of J-POST, separated into a small Go application for use with Muse. It works with MCP clients that support stdio. There is no interface to open: your MCP client runs the server and calls its tools.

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

If you already use J-POST, the server reads your saved credentials from `%USERPROFILE%\.jobtrack\settings.json`. It does not change that file.

Otherwise, create that file with your Adzuna credentials:

```json
{
  "adzunaAppId": "your-app-id",
  "adzunaAppKey": "your-app-key"
}
```

You can use another settings folder by setting `JOBTRACK_DATA_DIR`. Adzuna currently searches US listings. You can use the JobSpy boards without Adzuna credentials.

## Connect it to your assistant

Add this entry to your client's MCP server configuration, replacing the path with the location of your build. The surrounding configuration format depends on the client.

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

To run the server on another computer, your client can launch it through SSH instead. The server communicates over stdin and stdout, so it does not need a web server or listening port.

## Tools

| Tool | Description |
| --- | --- |
| `search_jobs` | Search multiple sources. Uses Adzuna and Indeed by default. |
| `search_adzuna` | Search Adzuna only. |
| `search_jobspy` | Search one board: `indeed`, `linkedin`, or `zip_recruiter`. |
| `check_setup` | Check credentials and JobSpy availability without showing API keys. |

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

To check the built server over MCP without running a job search:

```powershell
python tools/smoke.py ./jpost-standalone.exe --no-live
```

The smoke scripts need Python 3.12 or newer on Windows.
