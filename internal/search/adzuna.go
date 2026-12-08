// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package search

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Adzuna's official search API (free keys from developer.adzuna.com).
// Adapted from internal/discover/adzuna.go in J-POST; the only changes are
// the lean HTTP helper and an inlined date trim. The credentials are passed
// in by the caller (read from J-POST's settings store by internal/keystore)
// and are only ever placed in the request URL, never in errors or logs.

var (
	adzunaTimeout = 20 * time.Second
	// AdzunaBaseURL is a var so tests can point it at a local server.
	AdzunaBaseURL = "https://api.adzuna.com/v1/api/jobs/us/search/1"
)

// MaxAdzunaResults is Adzuna's results_per_page limit.
const MaxAdzunaResults = 50

type adzunaResponse struct {
	Results []struct {
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Created     string   `json:"created"`
		RedirectURL string   `json:"redirect_url"`
		SalaryMin   *float64 `json:"salary_min"`
		SalaryMax   *float64 `json:"salary_max"`
		Company     struct {
			DisplayName string `json:"display_name"`
		} `json:"company"`
		Location struct {
			DisplayName string `json:"display_name"`
		} `json:"location"`
	} `json:"results"`
}

// AdzunaSearch runs one Adzuna search with the given app id/key.
func AdzunaSearch(ctx context.Context, appID, appKey string, q Query, opts FetchOptions) ([]RawJob, error) {
	what := q.Term
	if q.RemoteOnly {
		what += " remote"
	}
	results := opts.Results
	if results <= 0 {
		results = DefaultPerSource
	}
	params := url.Values{"app_id": {appID}, "app_key": {appKey}, "results_per_page": {strconv.Itoa(min(results, MaxAdzunaResults))}, "what": {what}}
	if q.Location != "" {
		params.Set("where", q.Location)
	}
	if opts.HoursOld > 0 {
		params.Set("max_days_old", strconv.Itoa(opts.maxDaysOld()))
	}
	var parsed adzunaResponse
	if err := getJSON(ctx, "Adzuna", AdzunaBaseURL+"?"+params.Encode(), adzunaTimeout, &parsed); err != nil {
		return nil, err
	}
	out := make([]RawJob, 0, len(parsed.Results))
	for _, it := range parsed.Results {
		out = append(out, RawJob{
			Title: it.Title, Company: it.Company.DisplayName, Location: it.Location.DisplayName,
			MinAmount: it.SalaryMin, MaxAmount: it.SalaryMax, Interval: "yearly",
			Description: it.Description, DatePosted: datePart(it.Created), URL: it.RedirectURL, Site: "adzuna",
		})
	}
	return out, nil
}

// datePart trims an ISO timestamp to its date (what textproc.DatePart does
// for the values Adzuna returns).
func datePart(s string) string {
	if i := strings.IndexByte(s, 'T'); i > 0 {
		return s[:i]
	}
	return s
}
