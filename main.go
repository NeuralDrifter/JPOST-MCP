// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

// jpost-standalone is a lean MCP server that gives Muse the job-search
// half of J-POST — and nothing else. It is a standalone program, not part of
// J-POST: the Adzuna API search and the JobSpy board scraper were copied out
// of J-POST's internal/discover package, and the credentials are read (never
// written) from the same settings file J-POST keeps, by internal/keystore.
//
// It serves MCP over stdio, the same pattern as J-POST's own --ai-task-mcp
// mode: the client launches this executable and talks to it over its
// stdin/stdout. Run over SSH it is reachable across the Tailscale network
// without opening any port:
//
//	ssh your-host "C:\path\to\jpost-standalone\jpost-standalone.exe"
//
// Tools:
//
//	search_jobs    search several sources at once (adzuna, indeed, linkedin, zip_recruiter)
//	search_adzuna  Adzuna only (uses the API key stored in J-POST's settings)
//	search_jobspy  one scraped board via JobSpy (indeed, linkedin, zip_recruiter)
//	check_setup    report whether credentials and the JobSpy Python are in place
//	               (presence only — key values are never returned)
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if err := run(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "jpost-standalone:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, in io.Reader, out io.Writer) error {
	server := mcp.NewServer(&mcp.Implementation{Name: "jpost-standalone", Version: "1"}, nil)
	registerTools(server)
	return server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: nopWriteCloser{out}})
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
