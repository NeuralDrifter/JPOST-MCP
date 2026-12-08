// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package keystore

import (
	"errors"
	"os"
	"strings"
	"testing"
)

type fakeBackend struct {
	secret string
	err    error
	writes int
}

func (b *fakeBackend) Get(service, account string) (string, error) {
	if b.err != nil {
		return "", b.err
	}
	if b.secret == "" {
		return "", ErrNotFound
	}
	return b.secret, nil
}
func (b *fakeBackend) Set(service, account, value string) error {
	if b.err != nil {
		return b.err
	}
	if service != "JPOST-MCP" || account != "adzuna" {
		return errors.New("wrong credential identity")
	}
	b.secret = value
	b.writes++
	return nil
}
func (b *fakeBackend) Delete(service, account string) error {
	if b.err != nil {
		return b.err
	}
	if b.secret == "" {
		return ErrNotFound
	}
	b.secret = ""
	return nil
}

func TestStoreRoundTrip(t *testing.T) {
	backend := &fakeBackend{}
	store := NewStore(backend)
	if creds, err := store.LoadAdzuna(); err != nil || creds.AdzunaPresent() {
		t.Fatalf("missing: present=%v err=%v", creds.AdzunaPresent(), err)
	}
	if err := store.SaveAdzuna(" fake-id ", " fake-key "); err != nil {
		t.Fatal(err)
	}
	creds, err := store.LoadAdzuna()
	if err != nil {
		t.Fatal(err)
	}
	if creds.AdzunaAppID != "fake-id" || creds.AdzunaAppKey != "fake-key" || backend.writes != 1 {
		t.Fatal("credential pair did not roundtrip atomically")
	}
	if err := store.RemoveAdzuna(); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveAdzuna(); err != nil {
		t.Fatal("remove missing should be harmless", err)
	}
	if creds, err := store.LoadAdzuna(); err != nil || creds.AdzunaPresent() {
		t.Fatal("credential remained after removal")
	}
}

func TestStoreRejectsInvalidWithoutOverwriting(t *testing.T) {
	for _, pair := range [][2]string{{"", "key"}, {"id", " "}, {"id\n", "key\nx"}, {"id", strings.Repeat("k", 3000)}} {
		backend := &fakeBackend{secret: "existing"}
		if err := NewStore(backend).SaveAdzuna(pair[0], pair[1]); err == nil {
			t.Fatal("accepted invalid credentials")
		}
		if backend.secret != "existing" || backend.writes != 0 {
			t.Fatal("invalid input changed stored credentials")
		}
	}
}

func TestStoreRedactsBackendAndDecodeErrors(t *testing.T) {
	backend := &fakeBackend{err: errors.New("backend echoed secret-KEY")}
	store := NewStore(backend)
	_, loadErr := store.LoadAdzuna()
	for _, err := range []error{loadErr, store.SaveAdzuna("fake-id", "fake-key"), store.RemoveAdzuna()} {
		if err == nil || strings.Contains(err.Error(), "secret-KEY") {
			t.Fatalf("unredacted error=%v", err)
		}
	}
	for _, value := range []string{"secret-KEY", `{"appId":"fake-id"}`, `{"appId":123,"appKey":"secret-KEY"}`} {
		backend.err = nil
		backend.secret = value
		if _, err := store.LoadAdzuna(); err == nil || strings.Contains(err.Error(), "secret-KEY") {
			t.Fatalf("decode error=%v", err)
		}
	}
}

func TestStoreImportPreservesLegacyFile(t *testing.T) {
	dir := t.TempDir()
	body := `{"adzunaAppId":"fake-id","adzunaAppKey":"fake-key","pythonPath":"python"}`
	path := writeSettings(t, dir, body)
	backend := &fakeBackend{}
	store := NewStore(backend)
	if err := store.ImportAdzuna(dir); err != nil {
		t.Fatal(err)
	}
	creds, err := store.LoadAdzuna()
	if err != nil || !creds.AdzunaPresent() {
		t.Fatal("import failed", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != body {
		t.Fatal("import modified original settings")
	}
	for _, invalid := range []string{`{`, `{"adzunaAppId":"fake-id"}`, `{"adzunaAppId":42,"adzunaAppKey":"secret-KEY"}`} {
		writeSettings(t, dir, invalid)
		if err := store.ImportAdzuna(dir); err == nil || strings.Contains(err.Error(), "secret-KEY") {
			t.Fatalf("invalid import err=%v", err)
		}
	}
	if backend.writes != 1 {
		t.Fatal("failed import wrote credentials")
	}
}

func TestSettingsDoNotLoadPlaintextAdzuna(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"adzunaAppId":"plaintext-id","adzunaAppKey":"plaintext-key","pythonPath":"  python  "}`)
	creds, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if creds.AdzunaPresent() || creds.AdzunaAppID != "" || creds.AdzunaAppKey != "" {
		t.Fatal("plaintext credentials loaded without explicit import")
	}
	if creds.PythonPath != "python" {
		t.Fatal("Python setting lost")
	}
}

func TestPythonSettingsIgnoreMalformedLegacyCredentials(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"pythonPath":"python","adzunaAppId":42,"adzunaAppKey":{"unused":"value"}}`)
	settings, err := Load(dir)
	if err != nil || settings.PythonPath != "python" {
		t.Fatal("unused legacy fields broke Python settings", err)
	}
}
