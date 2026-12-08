// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

// Package keystore reads the API credentials J-POST stores, the same way
// J-POST reads them — and nothing more. It is READ-ONLY by design: there is
// no Save, no write-back, no rotation. The standalone server must never be
// able to overwrite the keys Michael keeps in J-POST's settings file.
//
// The store is the same file J-POST uses:
//
//	<data dir>/settings.json      (JSON, written by J-POST's SettingsStore)
//
// where the data dir is %USERPROFILE%\.jobtrack by default, overridable with
// the JOBTRACK_DATA_DIR environment variable — both copied from
// internal/settings/settings.go in J-POST (DefaultDataDir). Only the three
// fields this server needs are decoded: adzunaAppId, adzunaAppKey, pythonPath.
// Everything else in the file is ignored and never touched.
package keystore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Credentials are the subset of J-POST's settings this server uses.
type Credentials struct {
	AdzunaAppID  string
	AdzunaAppKey string
	PythonPath   string

	// SettingsFile is where the values were read from ("" when the file did
	// not exist). It is a path, never a secret, so it is safe to report.
	SettingsFile string
}

// AdzunaPresent reports whether both Adzuna credentials are stored. It never
// exposes the values themselves.
func (c Credentials) AdzunaPresent() bool {
	return c.AdzunaAppID != "" && c.AdzunaAppKey != ""
}

// settingsJSON mirrors the field names in J-POST's settings.json.
type settingsJSON struct {
	AdzunaAppID  string `json:"adzunaAppId"`
	AdzunaAppKey string `json:"adzunaAppKey"`
	PythonPath   string `json:"pythonPath"`
}

// DefaultDataDir mirrors settings.DefaultDataDir in J-POST.
func DefaultDataDir() string {
	if dir := os.Getenv("JOBTRACK_DATA_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".jobtrack")
}

// Load reads the credentials from the settings file in dir. A missing file is
// not an error: it returns empty credentials (J-POST has simply not saved any
// settings yet). The file is opened read-only and is never modified.
func Load(dir string) (Credentials, error) {
	path := filepath.Join(dir, "settings.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Credentials{}, nil
		}
		return Credentials{}, err
	}
	var raw settingsJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return Credentials{}, err
	}
	return Credentials{
		AdzunaAppID:  strings.TrimSpace(raw.AdzunaAppID),
		AdzunaAppKey: strings.TrimSpace(raw.AdzunaAppKey),
		PythonPath:   strings.TrimSpace(raw.PythonPath),
		SettingsFile: path,
	}, nil
}
