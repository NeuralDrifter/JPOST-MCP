// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// A lean version of J-POST's internal/httpapi client, keeping its one rule
// that matters here: a request URL is never put in an error, because the
// Adzuna URL carries the API key.

const maxResponseBytes = 32 << 20

var userAgent = "jpost-standalone/1.0 (personal job search for Muse)"

// getJSON performs a GET with a timeout, requires 200 OK and decodes the JSON
// body into out. source names the API in error messages (e.g. "Adzuna").
func getJSON(ctx context.Context, source, rawURL string, timeout time.Duration, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("could not build %s request", source)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%s timed out after %s", source, timeout)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%s request canceled: %w", source, err)
		}
		// Even inner transport errors can quote a keyed redirect URL.
		return fmt.Errorf("could not reach %s", source)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(errorMessage(source, resp.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("could not read %s response", source)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("unexpected %s response: invalid JSON or job data", source)
	}
	return nil
}

// Provider error bodies can echo the request URL, which carries credentials.
// Only controlled messages may cross this boundary.
func errorMessage(source string, status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Sprintf("%s rejected the API key (%d). Run jpost-standalone adzuna setup to update the OS credential store, or adzuna import after correcting J-POST's settings.", source, status)
	case status == http.StatusTooManyRequests:
		return fmt.Sprintf("%s is rate-limiting requests (%d). Try again later.", source, status)
	case status >= 500:
		return fmt.Sprintf("%s is temporarily unavailable (%d). Try again later.", source, status)
	}
	return fmt.Sprintf("%s returned an error (%d).", source, status)
}
