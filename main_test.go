// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"jpostsearch/internal/search"
)

func testClient(t *testing.T) (context.Context, *mcp.ClientSession) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	registerTools(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { serverSession.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return ctx, session
}

func fakeSettings(t *testing.T) {
	t.Helper()
	useCredentialBackend(t, &memoryCredentials{})
	if err := adzunaStore.SaveAdzuna("fake-id", "fake-key"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("JOBTRACK_DATA_DIR", dir)
	t.Setenv("JPOST_PYTHON", filepath.Join(dir, "missing-python.exe"))
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"adzunaAppId":"fake-id","adzunaAppKey":"fake-key"}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fakeAdzuna(t *testing.T, status int, body string) <-chan url.Values {
	t.Helper()
	requests := make(chan url.Values, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Query()
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	old := search.AdzunaBaseURL
	search.AdzunaBaseURL = srv.URL
	t.Cleanup(func() { search.AdzunaBaseURL = old })
	return requests
}

func callSearch(t *testing.T, tool string, arguments map[string]any) (*mcp.CallToolResult, searchOutcome) {
	t.Helper()
	ctx, client := testClient(t)
	result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	var outcome searchOutcome
	if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &outcome); err != nil {
		t.Fatal(err)
	}
	if outcome.Results == nil {
		t.Fatal("results must be an array, including on failure")
	}
	return result, outcome
}

func TestRegisteredTools(t *testing.T) {
	ctx, client := testClient(t)
	listed, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	if !reflect.DeepEqual(names, []string{"check_setup", "search_adzuna", "search_jobs", "search_jobspy"}) {
		t.Fatalf("tools=%v", names)
	}
}

func TestSearchJobsDefaultsPreservePartialResults(t *testing.T) {
	fakeSettings(t)
	requests := fakeAdzuna(t, 200, `{"results":[{"title":"Developer"}]}`)
	result, outcome := callSearch(t, "search_jobs", map[string]any{
		"term": "developer", "location": "Iowa", "remote_only": true, "hours_old": 25,
	})
	if result.IsError || len(outcome.Results) != 1 || outcome.Results[0].Title != "Developer" {
		t.Fatalf("partial result lost: %+v, isError=%v", outcome, result.IsError)
	}
	if len(outcome.Errors) != 1 || outcome.Errors["indeed"] == "" {
		t.Fatalf("default Indeed source not reported: %v", outcome.Errors)
	}
	select {
	case query := <-requests:
		for name, want := range map[string]string{"what": "developer remote", "where": "Iowa", "results_per_page": "20", "max_days_old": "2"} {
			if query.Get(name) != want {
				t.Errorf("%s=%q, want %q", name, query.Get(name), want)
			}
		}
	default:
		t.Fatal("default Adzuna source was not searched")
	}
}

func TestSearchJobsSourceOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		sources    []string
		status     int
		body       string
		wantJobs   int
		wantErrors []string
		wantError  bool
	}{
		{"normalized", []string{" ADZUNA "}, 200, `{"results":[{"title":"Developer"}]}`, 1, nil, false},
		{"invalid source", []string{"unknown"}, 200, `{"results":[]}`, 0, []string{"unknown"}, true},
		{"partial failure", []string{"adzuna", "unknown"}, 200, `{"results":[{"title":"Developer"}]}`, 1, []string{"unknown"}, false},
		{"complete failure", []string{"adzuna", "indeed"}, 503, `unavailable`, 0, []string{"adzuna", "indeed"}, true},
		{"empty success", []string{"adzuna"}, 200, `{"results":[]}`, 0, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeSettings(t)
			requests := fakeAdzuna(t, tc.status, tc.body)
			result, outcome := callSearch(t, "search_jobs", map[string]any{"sources": tc.sources, "results_per_source": 7})
			if result.IsError != tc.wantError || len(outcome.Results) != tc.wantJobs || len(outcome.Errors) != len(tc.wantErrors) {
				t.Fatalf("outcome=%+v, isError=%v", outcome, result.IsError)
			}
			for _, source := range tc.wantErrors {
				if outcome.Errors[source] == "" {
					t.Errorf("missing %s error", source)
				}
			}
			select {
			case query := <-requests:
				if query.Get("results_per_page") != "7" {
					t.Errorf("results_per_page=%s, want 7", query.Get("results_per_page"))
				}
			default:
				if tc.name != "invalid source" {
					t.Fatal("Adzuna was not searched")
				}
			}
		})
	}
}

func TestSingleSourceTools(t *testing.T) {
	fakeSettings(t)
	requests := fakeAdzuna(t, 200, `{"results":[{"title":"Developer"}]}`)
	result, outcome := callSearch(t, "search_adzuna", map[string]any{"results": 3})
	if result.IsError || len(outcome.Results) != 1 {
		t.Fatalf("Adzuna result=%+v", outcome)
	}
	if query := <-requests; query.Get("results_per_page") != "3" {
		t.Fatalf("results_per_page=%s", query.Get("results_per_page"))
	}
	result, outcome = callSearch(t, "search_jobspy", map[string]any{"site": " INDEED "})
	if !result.IsError || len(outcome.Errors) != 1 || outcome.Errors["indeed"] == "" {
		t.Fatalf("JobSpy failure=%+v", outcome)
	}
}

func TestToolRejectsInvalidArguments(t *testing.T) {
	fakeSettings(t)
	ctx, client := testClient(t)
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"search_jobs", map[string]any{"results_per_source": "many"}},
		{"search_adzuna", map[string]any{"results": "many"}},
		{"search_jobspy", map[string]any{"site": "unknown"}},
	} {
		result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err == nil && !result.IsError {
			t.Errorf("%s accepted invalid arguments", tc.tool)
		}
	}
}

func TestCheckSetupReportsPresenceWithoutKeys(t *testing.T) {
	fakeSettings(t)
	ctx, client := testClient(t)
	result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "check_setup", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	var report map[string]string
	if err := json.Unmarshal([]byte(text), &report); err != nil {
		t.Fatal(err)
	}
	if report["adzuna_credentials"] != "present" || !strings.HasPrefix(report["jobspy_import"], "failed:") {
		t.Fatalf("report=%v", report)
	}
	if strings.Contains(text, "fake-key") || strings.Contains(text, "fake-id") {
		t.Fatal("setup report exposed credentials")
	}
}
