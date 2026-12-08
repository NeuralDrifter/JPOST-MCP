// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test executable stands in for Python so process tests need no JobSpy install.
func TestMain(m *testing.M) {
	switch os.Getenv("JPOST_TEST_SCRAPER_PROCESS") {
	case "stderr":
		fmt.Fprintln(os.Stderr, "diagnostic log\nfixture import failed")
		os.Exit(7)
	case "failed-json":
		fmt.Println(`{"jobs":[{"title":"incomplete result"}]}`)
		os.Exit(7)
	case "success":
		fmt.Println(`{"jobs":[{"title":"Developer","site":"indeed"}]}`)
		os.Exit(0)
	case "hold-pipes":
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "JPOST_TEST_SCRAPER_PROCESS=pipe-child")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			panic(err)
		}
		if err := os.WriteFile(os.Getenv("JPOST_TEST_READY_FILE"), []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
			panic(err)
		}
		time.Sleep(10 * time.Second)
		os.Exit(0)
	case "pipe-child":
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRunScraperCancellationBoundsInheritedPipes(t *testing.T) {
	python, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(t.TempDir(), "child-pid")
	t.Setenv("JPOST_TEST_SCRAPER_PROCESS", "hold-pipes")
	t.Setenv("JPOST_TEST_READY_FILE", ready)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, err := RunJobSpy(ctx, python, "indeed", Query{}, FetchOptions{})
		finished <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	var childPID []byte
	for time.Now().Before(deadline) {
		childPID, err = os.ReadFile(ready)
		if err == nil && len(childPID) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil || len(childPID) == 0 {
		t.Fatal("fixture did not start its child")
	}
	pid, err := strconv.Atoi(string(childPID))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if process, err := os.FindProcess(pid); err == nil {
			process.Kill()
			process.Release()
		}
	})
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scraper cancellation waited for inherited pipe handles")
	}
}

func TestRunScraperPreservesStartupError(t *testing.T) {
	python := filepath.Join(t.TempDir(), "missing-python.exe")
	_, err := RunJobSpy(context.Background(), python, "indeed", Query{}, FetchOptions{})
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || !strings.Contains(err.Error(), "missing-python.exe") {
		t.Fatalf("startup error was lost: %v", err)
	}
}

func TestRunScraperPreservesContextErrors(t *testing.T) {
	python, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := RunJobSpy(ctx, python, "indeed", Query{}, FetchOptions{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}
	})
	t.Run("deadline", func(t *testing.T) {
		_, err := runScraperScript(context.Background(), python, time.Nanosecond)
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("want timeout with context.DeadlineExceeded, got %v", err)
		}
	})
}

func TestRunScraperPreservesProcessFailure(t *testing.T) {
	python, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"stderr", "failed-json"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("JPOST_TEST_SCRAPER_PROCESS", mode)
			jobs, err := RunJobSpy(context.Background(), python, "indeed", Query{}, FetchOptions{})
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 7 {
				t.Fatalf("want process exit 7, got jobs=%v, err=%v", jobs, err)
			}
			if len(jobs) != 0 {
				t.Fatalf("failed process returned successful results: %v", jobs)
			}
			if mode == "stderr" && !strings.Contains(err.Error(), "fixture import failed") {
				t.Fatalf("stderr diagnostic was lost: %v", err)
			}
		})
	}
}

func TestRunScraperReturnsSuccessfulJobs(t *testing.T) {
	python, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("JPOST_TEST_SCRAPER_PROCESS", "success")
	jobs, err := RunJobSpy(context.Background(), python, "indeed", Query{}, FetchOptions{})
	if err != nil || len(jobs) != 1 || jobs[0].Title != "Developer" {
		t.Fatalf("jobs=%v, err=%v", jobs, err)
	}
}
