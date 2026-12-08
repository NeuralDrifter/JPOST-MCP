// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestExecutableTransports(t *testing.T) {
	name := "jpost-test"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	build := exec.Command("go", "build", "-o", bin, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	for _, args := range [][]string{nil, {"--transport", "stdio"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		t.Cleanup(cancel)
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Stderr = &stderr
		client := mcp.NewClient(&mcp.Implementation{Name: "stdio-regression", Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
		if err != nil {
			cancel()
			t.Fatalf("stdio args=%v connect: %v stderr=%s", args, err, &stderr)
		}
		t.Cleanup(func() { session.Close() })
		listed, err := session.ListTools(ctx, nil)
		if err != nil || len(listed.Tools) != 4 {
			session.Close()
			cancel()
			t.Fatalf("stdio tools: %v", err)
		}
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "search_jobs", Arguments: map[string]any{"sources": []string{"fixture-unknown"}}})
		if err != nil {
			session.Close()
			cancel()
			t.Fatal(err)
		}
		var outcome searchOutcome
		if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &outcome); err != nil {
			t.Fatal(err)
		}
		if !result.IsError || len(outcome.Results) != 0 || outcome.Errors["fixture-unknown"] == "" {
			t.Fatal("stdio tool response changed")
		}
		if err := session.Close(); err != nil {
			cancel()
			t.Fatal(err)
		}
		cancel()
		if stderr.Len() != 0 {
			t.Fatalf("stdio wrote startup noise: %s", &stderr)
		}
	}
	t.Run("HTTP with bearer token", func(t *testing.T) { testHTTPExecutable(t, bin) })
}

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	copy := r.Clone(r.Context())
	copy.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(copy)
}

func testHTTPExecutable(t *testing.T, bin string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--transport=http", "--listen=127.0.0.1:0")
	cmd.Env = append(os.Environ(), "JPOST_HTTP_TOKEN=test-only-token")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	line, err := bufio.NewReader(stderr).ReadString('\n')
	if err != nil {
		t.Fatal("HTTP startup did not report an endpoint:", err)
	}
	endpoint := strings.TrimSpace(strings.TrimPrefix(line, "JPOST-MCP listening at "))
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") {
		t.Fatalf("unexpected endpoint=%s", endpoint)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "http-regression", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: &http.Client{Transport: bearerTransport{token: "test-only-token"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	listed, err := session.ListTools(ctx, nil)
	if err != nil || len(listed.Tools) != 4 {
		t.Fatalf("HTTP executable tools: %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatal("HTTP executable wrote startup text to stdout")
	}
}
