// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package search

import (
	"strings"
	"testing"
)

func TestParseScraperOutputReadsLastLine(t *testing.T) {
	out := []byte("some jobspy log noise\n{\"jobs\": [{\"title\": \"Dev\", \"company\": \"Co\", \"site\": \"indeed\", \"job_url\": \"https://example.invalid/1\"}]}\n")
	jobs, err := parseScraperOutput(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Title != "Dev" || jobs[0].Site != "indeed" {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestParseScraperOutputSurfacesErrorPayload(t *testing.T) {
	_, err := parseScraperOutput([]byte("{\"error\": \"could not import jobspy: boom\"}\n"))
	if err == nil || !strings.Contains(err.Error(), "could not import jobspy") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseScraperOutputEmptyJobsIsNotNil(t *testing.T) {
	jobs, err := parseScraperOutput([]byte("{\"jobs\": []}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if jobs == nil || len(jobs) != 0 {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestParseScraperOutputGarbage(t *testing.T) {
	if _, err := parseScraperOutput([]byte("not json at all\n")); err == nil {
		t.Fatal("expected an error for unreadable output")
	}
}
