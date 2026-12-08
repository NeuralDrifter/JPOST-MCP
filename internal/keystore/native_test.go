// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package keystore

import (
	"crypto/rand"
	"os"
	"testing"
)

func TestNativeCredentialRoundTrip(t *testing.T) {
	if os.Getenv("JPOST_TEST_OS_KEYRING") != "1" {
		t.Skip("set JPOST_TEST_OS_KEYRING=1 to test a temporary OS credential")
	}
	store := SystemStore()
	store.service = "JPOST-MCP-test-" + rand.Text()
	t.Cleanup(func() {
		if err := store.RemoveAdzuna(); err != nil {
			t.Error("remove temporary credential:", err)
		}
	})
	if err := store.SaveAdzuna("dummy-test-id", "dummy-test-key"); err != nil {
		t.Fatal(err)
	}
	creds, err := store.LoadAdzuna()
	if err != nil || creds.AdzunaAppID != "dummy-test-id" || creds.AdzunaAppKey != "dummy-test-key" {
		t.Fatal("OS credential did not roundtrip", err)
	}
	if err := store.RemoveAdzuna(); err != nil {
		t.Fatal(err)
	}
	creds, err = store.LoadAdzuna()
	if err != nil || creds.AdzunaPresent() {
		t.Fatal("temporary OS credential remained after removal", err)
	}
}
