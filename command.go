// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
)

const usage = `JPOST-MCP

Usage: jpost-standalone [--transport stdio|http] [--listen 127.0.0.1:8787]

No arguments starts stdio MCP, including when launched over SSH.
HTTP serves /mcp (Streamable HTTP) and /sse (legacy SSE) on this computer only.
Set JPOST_HTTP_TOKEN to require a bearer token for HTTP clients.

Adzuna credentials (OS credential store):
  jpost-standalone adzuna setup    Enter app ID and API key locally (hidden input)
  jpost-standalone adzuna import   Copy credentials from existing J-POST settings
  jpost-standalone adzuna remove   Remove this app's saved Adzuna credentials
`

func runCommand(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) error {
	if len(args) > 0 && args[0] == "adzuna" {
		return runAdzunaCommand(ctx, args[1:], in, errOut)
	}
	opts, err := parseOptions(args)
	if errors.Is(err, flag.ErrHelp) {
		_, err = fmt.Fprint(errOut, usage)
		return err
	}
	if err != nil {
		return err
	}
	if opts.transport == "stdio" {
		return run(ctx, in, out)
	}
	listener, err := net.Listen("tcp", opts.listen)
	if err != nil {
		return fmt.Errorf("start local HTTP listener: %w", err)
	}
	if _, err := fmt.Fprintf(errOut, "JPOST-MCP listening at http://%s/mcp\n", listener.Addr()); err != nil {
		return errors.Join(err, listener.Close())
	}
	return serveHTTP(ctx, listener, os.Getenv("JPOST_HTTP_TOKEN"))
}
