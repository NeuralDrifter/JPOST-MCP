// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"errors"
	"golang.org/x/term"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"jpostsearch/internal/keystore"
)

type memoryCredentials struct {
	value string
	err   error
}

func (b *memoryCredentials) Get(_, _ string) (string, error) {
	if b.err != nil {
		return "", b.err
	}
	if b.value == "" {
		return "", keystore.ErrNotFound
	}
	return b.value, nil
}
func (b *memoryCredentials) Set(_, _, value string) error {
	if b.err != nil {
		return b.err
	}
	b.value = value
	return nil
}
func (b *memoryCredentials) Delete(_, _ string) error {
	if b.err != nil {
		return b.err
	}
	b.value = ""
	return nil
}
func useCredentialBackend(t *testing.T, backend *memoryCredentials) {
	t.Helper()
	old := adzunaStore
	adzunaStore = keystore.NewStore(backend)
	t.Cleanup(func() { adzunaStore = old })
}

func TestAdzunaSetupPrompt(t *testing.T) {
	backend := &memoryCredentials{}
	useCredentialBackend(t, backend)
	answers := []string{"fake-id", "fake-key"}
	prompt := func(label string) (string, error) { answer := answers[0]; answers = answers[1:]; return answer, nil }
	var output bytes.Buffer
	if err := setupAdzuna(context.Background(), prompt, &output); err != nil {
		t.Fatal(err)
	}
	creds, err := adzunaStore.LoadAdzuna()
	if err != nil || !creds.AdzunaPresent() {
		t.Fatal("setup did not save credential pair", err)
	}
	if strings.Contains(output.String(), "fake-id") || strings.Contains(output.String(), "fake-key") {
		t.Fatal("setup echoed a credential")
	}
}

func TestAdzunaSetupAbortsOnInputError(t *testing.T) {
	backend := &memoryCredentials{}
	useCredentialBackend(t, backend)
	err := setupAdzuna(context.Background(), func(string) (string, error) { return "", errors.New("input failed") }, &bytes.Buffer{})
	if err == nil || backend.value != "" {
		t.Fatal("failed prompt saved credentials")
	}
}

func TestAdzunaSetupCancellationNeverSaves(t *testing.T) {
	backend := &memoryCredentials{}
	useCredentialBackend(t, backend)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls int
	err := setupAdzuna(ctx, func(string) (string, error) {
		calls++
		if calls == 2 {
			cancel()
		}
		return "fake-value", nil
	}, &bytes.Buffer{})
	if !errors.Is(err, context.Canceled) || backend.value != "" {
		t.Fatal("canceled setup saved a credential", err)
	}
}

func TestHiddenInputCancellationAndCtrlC(t *testing.T) {
	t.Run("cancel blocked read", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		terminal := term.NewTerminal(struct {
			io.Reader
			io.Writer
		}{reader, io.Discard}, "")
		done := make(chan error, 1)
		go func() { _, err := readHidden(ctx, terminal, "API key: "); done <- err }()
		if _, err := writer.Write([]byte("fake-key-without-newline")); err != nil {
			t.Fatal(err)
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("hidden prompt did not stop on cancellation")
		}
	})
	t.Run("Ctrl-C", func(t *testing.T) {
		var output bytes.Buffer
		terminal := term.NewTerminal(struct {
			io.Reader
			io.Writer
		}{strings.NewReader("fake-key\x03"), &output}, "")
		if _, err := readHidden(context.Background(), terminal, "API key: "); err == nil {
			t.Fatal("Ctrl-C was accepted as credential input")
		}
		if strings.Contains(output.String(), "fake-key") {
			t.Fatal("hidden input was echoed")
		}
	})
}

func TestCredentialCommandRejectsArgumentsAndNonTerminal(t *testing.T) {
	for _, args := range [][]string{{"setup", "secret"}, {"remove", "extra"}, {"import", "extra"}, {"show"}, nil, {"setup"}} {
		var out, stderr bytes.Buffer
		err := runCommand(context.Background(), append([]string{"adzuna"}, args...), strings.NewReader("id\nkey\n"), &out, &stderr)
		if err == nil {
			t.Fatalf("accepted args %v with nonterminal input", args)
		}
		if out.Len() != 0 || strings.Contains(stderr.String(), "key\n") {
			t.Fatal("credential command wrote to stdout or echoed input")
		}
	}
}

func TestAdzunaUnavailableDoesNotBlockJobSpy(t *testing.T) {
	fakeSettings(t)
	useCredentialBackend(t, &memoryCredentials{err: errors.New("locked-store-secret")})
	_, err := fetchJobSpy(context.Background(), searchArgs{}, "indeed")
	if err == nil || strings.Contains(err.Error(), "credential store") || strings.Contains(err.Error(), "locked-store-secret") {
		t.Fatalf("JobSpy did not reach its Python path: %v", err)
	}
	_, err = fetchAdzuna(context.Background(), searchArgs{})
	if err == nil || strings.Contains(err.Error(), "locked-store-secret") {
		t.Fatalf("Adzuna error=%v", err)
	}
	ctx, client := testClient(t)
	result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "check_setup", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "unavailable") || !strings.Contains(text, "jobspy_python") || strings.Contains(text, "locked-store-secret") {
		t.Fatalf("report=%s", text)
	}
}

func TestCommandHelpAndStdioDoNotUseHTTPToken(t *testing.T) {
	t.Setenv("JPOST_HTTP_TOKEN", "should-not-appear")
	for _, args := range [][]string{{"--help"}, nil, {"--transport", "stdio"}} {
		var out, stderr bytes.Buffer
		if err := runCommand(context.Background(), args, strings.NewReader(""), &out, &stderr); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String()+stderr.String(), "should-not-appear") {
			t.Fatal("token leaked into stdio/help")
		}
		if len(args) == 0 && stderr.Len() != 0 {
			t.Fatal("default stdio wrote startup noise")
		}
	}
}

func TestAdzunaIgnoresLegacyCredentialsUntilImport(t *testing.T) {
	fakeSettings(t)
	useCredentialBackend(t, &memoryCredentials{})
	_, err := fetchAdzuna(context.Background(), searchArgs{})
	if err == nil || !strings.Contains(err.Error(), "adzuna setup") {
		t.Fatalf("plaintext fallback used: %v", err)
	}
	path := filepath.Join(os.Getenv("JOBTRACK_DATA_DIR"), "settings.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runCommand(context.Background(), []string{"adzuna", "import"}, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	creds, err := adzunaStore.LoadAdzuna()
	if err != nil || !creds.AdzunaPresent() {
		t.Fatal("import command did not save credentials", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("original settings modified")
	}
	if stdout.Len() != 0 || strings.Contains(stderr.String(), "fake-key") {
		t.Fatal("import leaked credentials")
	}
	if err := runCommand(context.Background(), []string{"adzuna", "remove"}, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	creds, err = adzunaStore.LoadAdzuna()
	if err != nil || creds.AdzunaPresent() {
		t.Fatal("remove command did not remove credentials", err)
	}
}
