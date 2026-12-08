// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

// jpost-standalone is a lean MCP server that gives Muse the job-search
// half of J-POST — and nothing else. It is a standalone program, not part of
// J-POST: the Adzuna API search and the JobSpy board scraper were copied out
// of J-POST's internal/discover package. Adzuna credentials are stored in the
// OS credential store; Python settings can be read from J-POST settings.
//
// It defaults to MCP over stdio. The client launches this executable and
// talks over stdin/stdout. Muse can keep launching it over SSH without
// opening a port. --transport http enables local HTTP clients instead:
//
//	ssh your-host "C:\path\to\jpost-standalone\jpost-standalone.exe"
//
// Tools:
//
//	search_jobs    search several sources at once (adzuna, indeed, linkedin, zip_recruiter)
//	search_adzuna  Adzuna only (uses the OS credential store)
//	search_jobspy  one scraped board via JobSpy (indeed, linkedin, zip_recruiter)
//	check_setup    report whether credentials and the JobSpy Python are in place
//	               (presence only — key values are never returned)
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := runCommand(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "jpost-standalone:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, in io.Reader, out io.Writer) error {
	return newMCPServer().Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: nopWriteCloser{out}})
}

func newMCPServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "jpost-standalone", Version: "1"}, nil)
	registerTools(server)
	return server
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
