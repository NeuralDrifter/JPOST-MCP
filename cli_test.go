// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"testing"
)

func TestOptions(t *testing.T) {
	for _, tc := range []struct {
		name              string
		args              []string
		transport, listen string
	}{
		{"default", nil, "stdio", "127.0.0.1:8787"},
		{"explicit stdio", []string{"--transport", "stdio"}, "stdio", "127.0.0.1:8787"},
		{"http", []string{"--transport=http"}, "http", "127.0.0.1:8787"},
		{"localhost", []string{"--transport=http", "--listen=localhost:9000"}, "http", "127.0.0.1:9000"},
		{"IPv6", []string{"--transport=http", "--listen=[::1]:9000"}, "http", "[::1]:9000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseOptions(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if got.transport != tc.transport || got.listen != tc.listen {
				t.Fatalf("options=%+v", got)
			}
		})
	}
}

func TestOptionsRejectInvalid(t *testing.T) {
	for _, args := range [][]string{
		{"--transport=sse"}, {"--unknown"}, {"extra"}, {"--transport=http", "extra"},
		{"--listen=127.0.0.1:9000"},
		{"--transport=http", "--listen=0.0.0.0:8787"},
		{"--transport=http", "--listen=[::]:8787"},
		{"--transport=http", "--listen=example.com:8787"},
		{"--transport=http", "--listen=192.168.1.2:8787"},
		{"--transport=http", "--listen=127.0.0.1:bad"},
		{"--transport=http", "--listen=127.0.0.1:65536"},
		{"--transport=http", "--listen=:8787"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestOptionsHelp(t *testing.T) {
	if _, err := parseOptions([]string{"--help"}); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help error=%v", err)
	}
}
