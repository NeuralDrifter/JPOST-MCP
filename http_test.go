// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHTTPTransports(t *testing.T) {
	fakeSettings(t)
	fakeAdzuna(t, 200, `{"results":[{"title":"HTTP Developer"}]}`)
	for _, mode := range []string{"http", "sse"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(newHTTPHandler(""))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var transport mcp.Transport = &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}
			if mode == "sse" {
				transport = &mcp.SSEClientTransport{Endpoint: srv.URL + "/sse"}
			}
			client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
			session, err := client.Connect(ctx, transport, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			listed, err := session.ListTools(ctx, nil)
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
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "search_adzuna", Arguments: map[string]any{"term": "developer"}})
			if err != nil {
				t.Fatal(err)
			}
			var outcome searchOutcome
			if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &outcome); err != nil {
				t.Fatal(err)
			}
			if result.IsError || len(outcome.Results) != 1 || outcome.Results[0].Title != "HTTP Developer" {
				t.Fatalf("result=%+v", outcome)
			}
			setup, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "check_setup", Arguments: map[string]any{}})
			if err != nil {
				t.Fatal(err)
			}
			setupText := setup.Content[0].(*mcp.TextContent).Text
			if !strings.Contains(setupText, "present") || strings.Contains(setupText, "fake-key") {
				t.Fatal("HTTP setup status missing or exposed credentials")
			}
			other, err := client.Connect(ctx, transport, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Close()
			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := other.ListTools(ctx, nil); err != nil {
				t.Fatal("closing one client affected another:", err)
			}
		})
	}
}

func TestSSEBodyLimit(t *testing.T) {
	h := newHTTPHandler("")
	srv := httptest.NewServer(h)
	defer srv.Close()
	defer h.closeSessions()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.SSEClientTransport{Endpoint: srv.URL + "/sse"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "search_jobspy", Arguments: map[string]any{"site": "invalid", "term": strings.Repeat("x", 1<<20)}})
	if err == nil || !strings.Contains(err.Error(), "413") {
		t.Fatalf("oversized SSE request error=%v", err)
	}
}

func TestHTTPIPv6HostWithoutPort(t *testing.T) {
	req := httptest.NewRequest("POST", "http://[::1]/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Origin", "http://[::1]")
	w := httptest.NewRecorder()
	h := newHTTPHandler("")
	defer h.closeSessions()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("IPv6 loopback status=%d body=%s", w.Code, w.Body)
	}
}

func TestHTTPShutdownCancelsActiveTools(t *testing.T) {
	for _, mode := range []string{"http", "sse"} {
		t.Run(mode, func(t *testing.T) {
			h := newHTTPHandler("")
			started, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			h.server.AddTool(&mcp.Tool{Name: "wait", InputSchema: map[string]any{"type": "object"}}, func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				close(started)
				select {
				case <-ctx.Done():
					close(canceled)
				case <-release:
				}
				return textResult("finished", false), nil
			})
			srv := httptest.NewServer(h)
			defer srv.Close()
			defer func() { close(release); h.closeSessions() }()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
			var transport mcp.Transport = &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}
			if mode == "sse" {
				transport = &mcp.SSEClientTransport{Endpoint: srv.URL + "/sse"}
			}
			session, err := client.Connect(ctx, transport, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			go session.CallTool(ctx, &mcp.CallToolParams{Name: "wait", Arguments: map[string]any{}})
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("tool never started")
			}
			done := make(chan error, 1)
			go func() { done <- h.closeSessions() }()
			select {
			case <-done:
				select {
				case <-canceled:
				default:
					t.Fatal("tool stopped without cancellation")
				}
			case <-time.After(500 * time.Millisecond):
				t.Error("shutdown did not cancel active tool")
			}
		})
	}
}

func TestHTTPProtection(t *testing.T) {
	for _, path := range []string{"/mcp", "/sse", "/messages"} {
		for _, method := range []string{"GET", "POST"} {
			for _, tc := range []struct {
				name, host, origin, token string
				want                      int
			}{
				{"foreign host", "evil.test:8787", "", "Bearer test-http-secret", 403},
				{"foreign origin", "127.0.0.1:8787", "https://evil.test", "Bearer test-http-secret", 403},
				{"null origin", "127.0.0.1:8787", "null", "Bearer test-http-secret", 403},
				{"different port", "127.0.0.1:8787", "http://127.0.0.1:9999", "Bearer test-http-secret", 403},
				{"missing token", "127.0.0.1:8787", "", "", 401},
				{"wrong token", "127.0.0.1:8787", "", "Bearer wrong-secret", 401},
			} {
				t.Run(path+method+tc.name, func(t *testing.T) {
					req := httptest.NewRequest(method, "http://"+tc.host+path, strings.NewReader(`{}`))
					req.Header.Set("Content-Type", "application/json")
					if tc.origin != "" {
						req.Header.Set("Origin", tc.origin)
					}
					req.Header.Set("Authorization", tc.token)
					w := httptest.NewRecorder()
					newHTTPHandler("test-http-secret").ServeHTTP(w, req)
					if w.Code != tc.want {
						t.Fatalf("status=%d body=%s", w.Code, w.Body)
					}
					if strings.Contains(w.Body.String(), "secret") {
						t.Fatal("error disclosed token")
					}
				})
			}
		}
	}
}

func TestHTTPTokenAccepted(t *testing.T) {
	for _, origin := range []string{"", "http://127.0.0.1:8787"} {
		req := httptest.NewRequest("POST", "http://127.0.0.1:8787/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer test-http-secret")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h := newHTTPHandler("test-http-secret")
		h.ServeHTTP(w, req)
		h.closeSessions()
		if w.Code != 200 || !strings.Contains(w.Body.String(), "serverInfo") {
			t.Fatalf("status=%d body=%s", w.Code, w.Body)
		}
	}
}

func TestHTTPLimitsAndRoutes(t *testing.T) {
	h := newHTTPHandler("")
	defer h.closeSessions()
	for _, path := range []string{"/", "/unknown", "/mcp/"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8787"+path, nil))
		if w.Code != 404 {
			t.Fatalf("path=%s status=%d", path, w.Code)
		}
	}
	req := httptest.NewRequest("POST", "http://127.0.0.1:8787/mcp", strings.NewReader(strings.Repeat("x", (1<<20)+1)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 413 {
		t.Fatalf("oversized status=%d body=%s", w.Code, w.Body)
	}
}

func TestHTTPShutdownWithActiveSSE(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serveHTTP(ctx, listener, "") }()
	clientCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(clientCtx, &mcp.SSEClientTransport{Endpoint: "http://" + listener.Addr().String() + "/sse"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP server did not stop with an active SSE client")
	}
	resp, err := http.Get("http://" + listener.Addr().String() + "/mcp")
	if err == nil {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		t.Fatal("listener remained open")
	}
}
