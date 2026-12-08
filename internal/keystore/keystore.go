// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

// Package keystore keeps Adzuna credentials in the OS credential store and
// reads optional Python configuration from J-POST settings. Legacy settings
// are read only; plaintext API keys are used solely by an explicit import.
package keystore

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Credentials holds an Adzuna pair or local Python configuration.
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

// Load reads Python settings only. Adzuna searches use Store.LoadAdzuna.
func Load(dir string) (Credentials, error) {
	data, path, err := readSettings(dir)
	if err != nil {
		return Credentials{}, err
	}
	var raw struct {
		PythonPath string `json:"pythonPath"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return Credentials{}, errors.New("invalid J-POST Python settings")
	}
	return Credentials{PythonPath: strings.TrimSpace(raw.PythonPath), SettingsFile: path}, nil
}

func readSettings(dir string) ([]byte, string, error) {
	path := filepath.Join(dir, "settings.json")
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []byte("{}"), "", nil
		}
		return nil, "", errors.New("could not read J-POST settings")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return nil, "", errors.New("could not read J-POST settings (maximum 1 MiB)")
	}
	if !json.Valid(data) {
		return nil, "", errors.New("invalid J-POST settings JSON")
	}
	return data, path, nil
}
