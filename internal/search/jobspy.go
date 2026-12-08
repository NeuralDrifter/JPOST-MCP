// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package search

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// The JobSpy scraper (Indeed, LinkedIn, ZipRecruiter): scraper.py run with a
// Python that has python-jobspy installed. Adapted from
// internal/discover/jobspy.go in J-POST, with python resolution following
// the same order J-POST uses (see FindPython).

//go:embed scraper.py
var scraperScript []byte

var (
	jobspyTimeout   = 90 * time.Second
	selfTestTimeout = 30 * time.Second
)

// A launcher can leave descendants holding its stdout/stderr handles open.
const scraperPipeDrainTimeout = 250 * time.Millisecond

// JobSpySites are the board ids the scraper accepts — the same ids J-POST's
// source registry uses (note zip_recruiter, JobSpy's spelling).
var JobSpySites = []string{"indeed", "linkedin", "zip_recruiter"}

// envPythons are the places an environment folder keeps its python: a venv
// under Scripts (bin elsewhere), a conda env at the top level. Copied from
// internal/pyenv in J-POST.
func envPythons(envDir string) []string {
	if runtime.GOOS == "windows" {
		return []string{filepath.Join(envDir, "Scripts", "python.exe"), filepath.Join(envDir, "python.exe")}
	}
	return []string{filepath.Join(envDir, "bin", "python")}
}

func exeDir() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(p)
}

// FindPython locates the Python that has JobSpy, in J-POST's order: the
// Settings override first, then a venv beside this executable, then a venv
// in the working directory. One addition for the standalone layout: the
// JPOST_VENV_DIR environment variable may name an existing venv folder
// (e.g. J-POST's own venv) to reuse instead of installing a second one.
func FindPython(override string) (string, error) {
	var candidates []string
	if override = strings.TrimSpace(override); override != "" {
		candidates = append(candidates, override)
	}
	if dir := exeDir(); dir != "" {
		candidates = append(candidates, envPythons(filepath.Join(dir, "venv"))...)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, envPythons(filepath.Join(cwd, "venv"))...)
	}
	if v := os.Getenv("JPOST_VENV_DIR"); v != "" {
		candidates = append(candidates, envPythons(v)...)
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("Python with JobSpy not found (checked %s). Set the Python path in J-POST's Settings, put a venv beside the server, or set JPOST_VENV_DIR", strings.Join(candidates, ", "))
}

var errUnreadableOutput = errors.New("unreadable scraper output")

// parseScraperOutput reads the JSON payload from the last non-empty stdout
// line, ignoring any log noise printed before it.
func parseScraperOutput(out []byte) ([]RawJob, error) {
	line := lastLine(string(out))
	var payload struct {
		Jobs  []RawJob `json:"jobs"`
		Error string   `json:"error"`
	}
	if line == "" || json.Unmarshal([]byte(line), &payload) != nil {
		return nil, fmt.Errorf("%w: %q", errUnreadableOutput, truncate(line, 200))
	}
	if payload.Error != "" {
		return nil, errors.New(payload.Error)
	}
	if payload.Jobs == nil {
		payload.Jobs = []RawJob{}
	}
	return payload.Jobs, nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func runScraperScript(ctx context.Context, python string, timeout time.Duration, args ...string) ([]RawJob, error) {
	f, err := os.CreateTemp("", "jpost_scraper_*.py")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(scraperScript); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, append([]string{f.Name()}, args...)...)
	cmd.WaitDelay = scraperPipeDrainTimeout
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if err := ctx.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("scraper timed out: %w", err)
		}
		return nil, fmt.Errorf("scraper canceled: %w", err)
	}
	if runErr != nil {
		if detail := lastLine(stderr.String()); detail != "" {
			return nil, fmt.Errorf("scraper failed: %w: %s", runErr, detail)
		}
		return nil, fmt.Errorf("scraper failed: %w", runErr)
	}
	return parseScraperOutput(stdout.Bytes())
}

// RunJobSpy runs one JobSpy search for a single site (indeed, linkedin or
// zip_recruiter).
func RunJobSpy(ctx context.Context, python, site string, q Query, opts FetchOptions) ([]RawJob, error) {
	args := []string{"--site", site, "--term", q.Term, "--location", q.Location}
	if q.RemoteOnly {
		args = append(args, "--remote")
	}
	if opts.Results > 0 {
		args = append(args, "--results", strconv.Itoa(opts.Results))
	}
	if opts.HoursOld > 0 {
		args = append(args, "--hours-old", strconv.Itoa(opts.HoursOld))
	}
	return runScraperScript(ctx, python, jobspyTimeout, args...)
}

// CheckScraper verifies that python can import JobSpy.
func CheckScraper(ctx context.Context, python string) error {
	_, err := runScraperScript(ctx, python, selfTestTimeout, "--self-test")
	return err
}
