// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"jpostsearch/internal/keystore"
	"jpostsearch/internal/search"
)

// loadCredentials reads optional Python settings, without loading API keys.
func loadCredentials() (keystore.Credentials, error) {
	return keystore.Load(keystore.DefaultDataDir())
}

// findPython resolves the JobSpy Python: JPOST_PYTHON env, then the Python
// path stored in J-POST's settings, then venv discovery (search.FindPython).
func findPython(creds keystore.Credentials) (string, error) {
	if p := os.Getenv("JPOST_PYTHON"); p != "" {
		return p, nil
	}
	return search.FindPython(creds.PythonPath)
}

type searchArgs struct {
	Term             string   `json:"term"`
	Location         string   `json:"location"`
	RemoteOnly       bool     `json:"remote_only"`
	Results          int      `json:"results"`
	ResultsPerSource int      `json:"results_per_source"`
	HoursOld         int      `json:"hours_old"`
	Site             string   `json:"site"`
	Sources          []string `json:"sources"`
}

var queryProperties = map[string]any{
	"term":        map[string]any{"type": "string", "description": "Search terms, e.g. a job title or keywords."},
	"location":    map[string]any{"type": "string", "description": "City/state or area to search in; empty for anywhere."},
	"remote_only": map[string]any{"type": "boolean", "description": "Only remote jobs."},
	"hours_old":   map[string]any{"type": "integer", "description": "Only postings newer than this many hours; 0 for no limit."},
}

func schemaWith(props map[string]any, extra map[string]any) map[string]any {
	merged := make(map[string]any, len(props)+len(extra))
	for k, v := range props {
		merged[k] = v
	}
	for k, v := range extra {
		merged[k] = v
	}
	return map[string]any{"type": "object", "properties": merged}
}

func (a searchArgs) query() search.Query {
	return search.Query{Term: a.Term, Location: a.Location, RemoteOnly: a.RemoteOnly}
}

func (a searchArgs) options() search.FetchOptions {
	return search.FetchOptions{Results: a.Results, HoursOld: a.HoursOld}
}

// searchOutcome is what the search tools return: the jobs found, plus one
// error string per source that failed (a failed source never hides the
// results the other sources returned).
type searchOutcome struct {
	Results []search.RawJob   `json:"results"`
	Errors  map[string]string `json:"errors,omitempty"`
}

func jsonResult(v any, isError bool) *mcp.CallToolResult {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return textResult("could not encode result: "+err.Error(), true)
	}
	return textResult(string(data), isError)
}

func textResult(text string, isError bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}, IsError: isError}
}

func fetchAdzuna(ctx context.Context, a searchArgs) ([]search.RawJob, error) {
	creds, err := adzunaStore.LoadAdzuna()
	if err != nil {
		return nil, err
	}
	if !creds.AdzunaPresent() {
		return nil, fmt.Errorf("Adzuna credentials missing; run jpost-standalone adzuna setup (or adzuna import for existing J-POST settings)")
	}
	return search.AdzunaSearch(ctx, creds.AdzunaAppID, creds.AdzunaAppKey, a.query(), a.options())
}

func fetchJobSpy(ctx context.Context, a searchArgs, site string) ([]search.RawJob, error) {
	creds, err := loadCredentials()
	if err != nil {
		return nil, fmt.Errorf("could not read J-POST's settings: %w", err)
	}
	python, err := findPython(creds)
	if err != nil {
		return nil, err
	}
	return search.RunJobSpy(ctx, python, site, a.query(), a.options())
}

func registerTools(server *mcp.Server) {
	server.AddTool(&mcp.Tool{
		Name:        "search_adzuna",
		Description: "Search Adzuna for jobs using credentials saved in the OS credential store. Returns the postings found.",
		InputSchema: schemaWith(queryProperties, map[string]any{
			"results": map[string]any{"type": "integer", "description": "How many results to return (default 20, max 50)."},
		}),
	}, withSearchArgs(handleAdzuna))
	server.AddTool(&mcp.Tool{
		Name:        "search_jobspy",
		Description: "Scrape one job board (indeed, linkedin or zip_recruiter) with JobSpy, the way J-POST's Discover page does. Can take up to ~90 seconds.",
		InputSchema: schemaWith(queryProperties, map[string]any{
			"site":    map[string]any{"type": "string", "enum": search.JobSpySites, "description": "Which board to scrape."},
			"results": map[string]any{"type": "integer", "description": "How many results to return (default 20)."},
		}),
	}, withSearchArgs(handleJobSpy))
	server.AddTool(&mcp.Tool{
		Name:        "search_jobs",
		Description: "Search several sources at once (any of adzuna, indeed, linkedin, zip_recruiter; default adzuna + indeed) and return all postings found, with a per-source error for any source that failed.",
		InputSchema: schemaWith(queryProperties, map[string]any{
			"sources":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Sources to search; default [adzuna, indeed]."},
			"results_per_source": map[string]any{"type": "integer", "description": "Results per source (default 20)."},
		}),
	}, withSearchArgs(handleSearchJobs))
	server.AddTool(&mcp.Tool{
		Name:        "check_setup",
		Description: "Report whether Adzuna credentials are available in the OS credential store (never their values) and whether a Python with JobSpy is available.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
	}, handleCheckSetup)
}

func withSearchArgs(handler func(context.Context, searchArgs) *mcp.CallToolResult) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args searchArgs
		if req.Params.Arguments != nil {
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return textResult("invalid arguments: "+err.Error(), true), nil
			}
		}
		return handler(ctx, args), nil
	}
}

func handleAdzuna(ctx context.Context, args searchArgs) *mcp.CallToolResult {
	jobs, err := fetchAdzuna(ctx, args)
	return singleSourceResult("adzuna", jobs, err)
}

func handleJobSpy(ctx context.Context, args searchArgs) *mcp.CallToolResult {
	site := strings.ToLower(strings.TrimSpace(args.Site))
	if !isJobSpySite(site) {
		return textResult(fmt.Sprintf("unknown site %q — use one of %s", args.Site, strings.Join(search.JobSpySites, ", ")), true)
	}
	jobs, err := fetchJobSpy(ctx, args, site)
	return singleSourceResult(site, jobs, err)
}

func singleSourceResult(source string, jobs []search.RawJob, err error) *mcp.CallToolResult {
	outcome := searchOutcome{Results: []search.RawJob{}}
	outcome.add(source, jobs, err)
	return outcome.toolResult()
}

func handleSearchJobs(ctx context.Context, args searchArgs) *mcp.CallToolResult {
	sources := args.Sources
	if len(sources) == 0 {
		sources = []string{"adzuna", "indeed"}
	}
	args.Results = args.ResultsPerSource
	if args.Results <= 0 {
		args.Results = search.DefaultPerSource
	}
	outcome := searchOutcome{Results: []search.RawJob{}}
	for _, source := range sources {
		source = strings.ToLower(strings.TrimSpace(source))
		jobs, err := fetchSource(ctx, source, args)
		outcome.add(source, jobs, err)
	}
	return outcome.toolResult()
}

func fetchSource(ctx context.Context, source string, args searchArgs) ([]search.RawJob, error) {
	switch {
	case source == "adzuna":
		return fetchAdzuna(ctx, args)
	case isJobSpySite(source):
		return fetchJobSpy(ctx, args, source)
	default:
		return nil, fmt.Errorf("unknown source %q", source)
	}
}

func (outcome *searchOutcome) add(source string, jobs []search.RawJob, err error) {
	if err == nil {
		outcome.Results = append(outcome.Results, jobs...)
		return
	}
	if outcome.Errors == nil {
		outcome.Errors = make(map[string]string)
	}
	outcome.Errors[source] = err.Error()
}

func (outcome searchOutcome) toolResult() *mcp.CallToolResult {
	return jsonResult(outcome, len(outcome.Results) == 0 && len(outcome.Errors) > 0)
}

func handleCheckSetup(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	report := map[string]any{}
	adzuna, keyErr := adzunaStore.LoadAdzuna()
	report["adzuna_credentials"] = presence(adzuna.AdzunaPresent())
	report["adzuna_credential_store"] = "OS credential store"
	if keyErr != nil {
		report["adzuna_credentials"] = "unavailable"
		report["adzuna_error"] = keyErr.Error()
	}
	creds, err := loadCredentials()
	if err != nil {
		report["settings_error"] = err.Error()
	}
	report["settings_file"] = creds.SettingsFile
	python, err := findPython(creds)
	if err != nil {
		report["jobspy_python"] = "not found: " + err.Error()
		return jsonResult(report, false), nil
	}
	report["jobspy_python"] = python
	report["jobspy_import"] = scraperImportStatus(ctx, python)
	return jsonResult(report, false), nil
}

func scraperImportStatus(ctx context.Context, python string) string {
	if err := search.CheckScraper(ctx, python); err != nil {
		return "failed: " + err.Error()
	}
	return "ok"
}

func presence(ok bool) string {
	if ok {
		return "present"
	}
	return "absent"
}

func isJobSpySite(site string) bool {
	i := sort.SearchStrings(search.JobSpySites, site)
	return i < len(search.JobSpySites) && search.JobSpySites[i] == site
}
