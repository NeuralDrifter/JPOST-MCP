// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type httpMCP struct {
	server  *mcp.Server
	handler http.Handler
	cancel  context.CancelFunc
}

func newHTTPHandler(token string) *httpMCP {
	lifetime, cancel := context.WithCancel(context.Background())
	server := newMCPServer()
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			ctx, cancelRequest := context.WithCancel(ctx)
			stop := context.AfterFunc(lifetime, cancelRequest)
			defer stop()
			defer cancelRequest()
			return next(ctx, method, req)
		}
	})
	getServer := func(*http.Request) *mcp.Server { return server }
	streamable := mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{
		SessionTimeout: 5 * time.Minute, MaxRequestBodyBytes: 1 << 20,
		PropagateRequestCancellation: true,
	})
	sse := mcp.NewSSEHandler(getServer, &mcp.SSEOptions{MaxRequestBodyBytes: 1 << 20})
	mux := http.NewServeMux()
	mux.Handle("/mcp", streamable)
	mux.Handle("/sse", sse)
	mux.Handle("POST /messages", sse)
	return &httpMCP{server: server, handler: protectHTTP(mux, token), cancel: cancel}
}

func (h *httpMCP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.handler.ServeHTTP(w, r)
}

func protectHTTP(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !localRequest(r) {
			http.Error(w, "local requests only", http.StatusForbidden)
			return
		}
		if token != "" && !validBearer(r, token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="JPOST-MCP"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func localRequest(r *http.Request) bool {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	ip := net.ParseIP(host)
	if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) != 1 || origins[0] == "" {
		return false
	}
	origin, err := url.Parse(origins[0])
	return err == nil && origin.Scheme == "http" && strings.EqualFold(origin.Host, r.Host) &&
		origin.User == nil && origin.Path == "" && origin.RawQuery == "" && origin.Fragment == ""
}

func validBearer(r *http.Request, token string) bool {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return false
	}
	scheme, value, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	got, want := sha256.Sum256([]byte(value)), sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

func (h *httpMCP) closeSessions() error {
	h.cancel()
	var errs []error
	for _, session := range slices.Collect(h.server.Sessions()) {
		errs = append(errs, session.Close())
	}
	return errors.Join(errs...)
}

func serveHTTP(ctx context.Context, listener net.Listener, token string) error {
	handler := newHTTPHandler(token)
	server := &http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, IdleTimeout: 2 * time.Minute,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	stopped := make(chan struct{})
	watcher := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			watcher <- server.Close()
		case <-stopped:
			watcher <- nil
		}
	}()
	err := server.Serve(listener)
	close(stopped)
	closeErr := <-watcher
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return errors.Join(err, closeErr, handler.closeSessions())
}
