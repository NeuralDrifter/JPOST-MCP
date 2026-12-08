// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package keystore

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSettings(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadReadsOnlyTheFieldsItNeeds(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{
		"adzunaAppId": "test-app-id",
		"adzunaAppKey": "test-app-key",
		"pythonPath": "C:\\Python\\python.exe",
		"geminiKey": "some-other-key-that-must-be-ignored",
		"followUpDays": 7
	}`)
	creds, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if creds.AdzunaAppID != "test-app-id" || creds.AdzunaAppKey != "test-app-key" {
		t.Fatalf("adzuna credentials not loaded: present=%v", creds.AdzunaPresent())
	}
	if creds.PythonPath != `C:\Python\python.exe` {
		t.Fatalf("pythonPath = %q", creds.PythonPath)
	}
	if !creds.AdzunaPresent() {
		t.Fatal("AdzunaPresent should be true")
	}
}

func TestLoadMissingFileIsEmptyNotError(t *testing.T) {
	creds, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if creds.AdzunaPresent() {
		t.Fatal("no settings file means no credentials")
	}
}

// TestLoadNeverModifiesTheFile pins the hard rule: loading credentials is
// read-only. The file's bytes must be identical afterwards.
func TestLoadNeverModifiesTheFile(t *testing.T) {
	dir := t.TempDir()
	body := "{\n  \"adzunaAppId\": \"id\",\n  \"adzunaAppKey\": \"key\"\n}\n"
	path := writeSettings(t, dir, body)
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != body {
		t.Fatalf("settings file changed by Load:\nbefore %q\nafter  %q", body, after)
	}
}

func TestDefaultDataDirHonoursJobtrackOverride(t *testing.T) {
	t.Setenv("JOBTRACK_DATA_DIR", filepath.Join("some", "dir"))
	if got := DefaultDataDir(); got != filepath.Join("some", "dir") {
		t.Fatalf("DefaultDataDir = %q", got)
	}
}
