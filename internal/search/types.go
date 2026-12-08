// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

// Package search holds the two job-search engines copied out of J-POST's
// internal/discover package: the Adzuna API search (adzuna.go) and the
// JobSpy scraper runner (jobspy.go + scraper.py). The types here are the
// subset of discover.go the standalone server needs.
package search

// DefaultPerSource is how many results one source returns when the caller
// does not ask for a specific count.
const DefaultPerSource = 20

// FetchOptions are the per-source limits passed to a scraper or API.
type FetchOptions struct {
	Results  int
	HoursOld int // 0 = no age limit
}

// maxDaysOld is HoursOld in whole days, rounded up, for APIs that filter by day.
func (o FetchOptions) maxDaysOld() int { return (o.HoursOld + 23) / 24 }

// Query is one job search, as the MCP tools accept it.
type Query struct {
	Term       string `json:"term"`
	Location   string `json:"location"`
	RemoteOnly bool   `json:"remoteOnly"`
}

// RawJob is one posting as reported by a single source. Field names and JSON
// tags match J-POST's discover.RawJob, which is also the shape scraper.py
// emits, so results look the same as they do inside J-POST.
type RawJob struct {
	Title       string   `json:"title"`
	Company     string   `json:"company"`
	Location    string   `json:"location"`
	IsRemote    bool     `json:"is_remote"`
	MinAmount   *float64 `json:"min_amount"`
	MaxAmount   *float64 `json:"max_amount"`
	Interval    string   `json:"interval"`
	Description string   `json:"description"`
	DatePosted  string   `json:"date_posted"`
	URL         string   `json:"job_url"`
	Site        string   `json:"site"`
}
