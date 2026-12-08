// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

type serverOptions struct {
	transport string
	listen    string
}

func parseOptions(args []string) (serverOptions, error) {
	var opts serverOptions
	flags := flag.NewFlagSet("jpost-standalone", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.transport, "transport", "stdio", "stdio or http")
	flags.StringVar(&opts.listen, "listen", "127.0.0.1:8787", "HTTP loopback address")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 {
		return opts, errors.New("unexpected arguments; use --help for usage")
	}
	if opts.transport != "stdio" && opts.transport != "http" {
		return opts, errors.New("transport must be stdio or http")
	}
	var listenSet bool
	flags.Visit(func(f *flag.Flag) { listenSet = listenSet || f.Name == "listen" })
	if opts.transport == "stdio" && listenSet {
		return opts, errors.New("--listen requires --transport http")
	}
	address, err := loopbackAddress(opts.listen)
	opts.listen = address
	return opts, err
}

func loopbackAddress(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", errors.New("listen address must be a loopback host:port")
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", errors.New("HTTP is local only; use localhost or a loopback IP")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return "", fmt.Errorf("listen port must be a number from 0 to 65535")
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}
