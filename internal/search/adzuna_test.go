// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package search

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdzunaErrorsNeverEchoResponseBodies(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 422, 429, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, "provider diagnostic: ", r.URL.String())
			}))
			defer srv.Close()
			old := AdzunaBaseURL
			AdzunaBaseURL = srv.URL
			t.Cleanup(func() { AdzunaBaseURL = old })

			_, err := AdzunaSearch(context.Background(), "private-app-id", "private-app-key", Query{}, FetchOptions{})
			if err == nil {
				t.Fatal("expected an HTTP error")
			}
			for _, secret := range []string{"private-app-id", "private-app-key", "app_key", "provider diagnostic"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("response body reached the caller: %v", err)
				}
			}
			if !strings.Contains(err.Error(), "Adzuna") || !strings.Contains(err.Error(), fmt.Sprint(status)) {
				t.Fatalf("error lost source or status: %v", err)
			}
			if (status == 401 || status == 403) && !strings.Contains(err.Error(), "adzuna setup") {
				t.Fatal("authentication error did not explain how to update OS credentials")
			}
		})
	}
}

func TestAdzunaRedirectErrorNeverEchoesCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://[invalid?"+r.URL.RawQuery)
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	old := AdzunaBaseURL
	AdzunaBaseURL = srv.URL
	t.Cleanup(func() { AdzunaBaseURL = old })
	_, err := AdzunaSearch(context.Background(), "private-app-id", "private-app-key", Query{}, FetchOptions{})
	if err == nil {
		t.Fatal("expected invalid redirect to fail")
	}
	for _, secret := range []string{"private-app-id", "private-app-key", "app_key"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("redirect error exposed credentials: %v", err)
		}
	}
}

func TestAdzunaDecodeErrorNeverEchoesResponseValues(t *testing.T) {
	const numericKey = "12345678901234567890e9999"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"results":[{"salary_min":%s}]}`, numericKey)
	}))
	defer srv.Close()
	old := AdzunaBaseURL
	AdzunaBaseURL = srv.URL
	t.Cleanup(func() { AdzunaBaseURL = old })
	_, err := AdzunaSearch(context.Background(), "private-app-id", numericKey, Query{}, FetchOptions{})
	if err == nil {
		t.Fatal("expected an overflowing salary to fail decoding")
	}
	if strings.Contains(err.Error(), numericKey) {
		t.Fatalf("decode error exposed response values: %v", err)
	}
}

// TestAdzunaSearchAgainstFakeServer runs the Adzuna path end to end against
// a local test server with fake credentials — the real key is never used in
// tests.
func TestAdzunaSearchAgainstFakeServer(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{
			"title": "Software Developer",
			"description": "Build things.",
			"created": "2026-12-01T10:20:30Z",
			"redirect_url": "https://example.invalid/job/1",
			"salary_min": 90000.0,
			"salary_max": 120000.0,
			"company": {"display_name": "Example Co"},
			"location": {"display_name": "Des Moines, Iowa"}
		}]}`))
	}))
	defer srv.Close()

	old := AdzunaBaseURL
	AdzunaBaseURL = srv.URL
	defer func() { AdzunaBaseURL = old }()

	jobs, err := AdzunaSearch(context.Background(), "fake-id", "fake-key",
		Query{Term: "developer", Location: "Des Moines, IA"}, FetchOptions{Results: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	j := jobs[0]
	if j.Title != "Software Developer" || j.Company != "Example Co" || j.Location != "Des Moines, Iowa" {
		t.Fatalf("job fields wrong: %+v", j)
	}
	if j.DatePosted != "2026-12-01" {
		t.Fatalf("date_posted = %q, want the date part only", j.DatePosted)
	}
	if j.Site != "adzuna" || j.Interval != "yearly" || j.MinAmount == nil || *j.MinAmount != 90000 {
		t.Fatalf("job fields wrong: %+v", j)
	}
	for _, want := range []string{"app_id=fake-id", "app_key=fake-key", "results_per_page=5", "what=developer", "where=Des+Moines"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("request query %q missing %q", gotQuery, want)
		}
	}
}

// TestAdzunaErrorNeverLeaksTheKey pins the httpapi rule copied from J-POST:
// an error must never contain the request URL, because the URL holds the key.
func TestAdzunaErrorNeverLeaksTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	old := AdzunaBaseURL
	AdzunaBaseURL = srv.URL
	defer func() { AdzunaBaseURL = old }()

	_, err := AdzunaSearch(context.Background(), "fake-id", "fake-key-SECRET",
		Query{Term: "developer"}, FetchOptions{})
	if err == nil {
		t.Fatal("expected an error for a 401 response")
	}
	if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "app_key") {
		t.Fatalf("error leaks credential material: %v", err)
	}
}
