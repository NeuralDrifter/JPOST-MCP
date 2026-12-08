// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package keystore

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

var (
	ErrNotFound           = errors.New("credential not found")
	ErrUnavailable        = errors.New("OS credential store unavailable; unlock it and run under the user who saved the credentials")
	ErrInvalidCredentials = errors.New("Adzuna app ID and API key must both be valid, nonempty values")
)

type Backend interface {
	Get(service, account string) (string, error)
	Set(service, account, secret string) error
	Delete(service, account string) error
}

type Store struct {
	backend Backend
	service string
}

type adzunaSecret struct {
	AppID  string `json:"appId"`
	AppKey string `json:"appKey"`
}

func NewStore(backend Backend) *Store {
	return &Store{backend: backend, service: "JPOST-MCP"}
}

func (s *Store) LoadAdzuna() (Credentials, error) {
	secret, err := s.backend.Get(s.service, "adzuna")
	if errors.Is(err, ErrNotFound) {
		return Credentials{}, nil
	}
	if err != nil {
		return Credentials{}, ErrUnavailable
	}
	var pair adzunaSecret
	if json.Unmarshal([]byte(secret), &pair) != nil || !validPair(pair) {
		return Credentials{}, ErrInvalidCredentials
	}
	return Credentials{AdzunaAppID: pair.AppID, AdzunaAppKey: pair.AppKey}, nil
}

func validPair(pair adzunaSecret) bool {
	return pair.AppID != "" && pair.AppKey != "" &&
		!strings.ContainsFunc(pair.AppID+pair.AppKey, unicode.IsControl)
}

func (s *Store) SaveAdzuna(appID, appKey string) error {
	pair := adzunaSecret{AppID: strings.TrimSpace(appID), AppKey: strings.TrimSpace(appKey)}
	if !validPair(pair) {
		return ErrInvalidCredentials
	}
	secret, err := json.Marshal(pair)
	if err != nil || len(secret) > 2400 {
		return ErrInvalidCredentials
	}
	if s.backend.Set(s.service, "adzuna", string(secret)) != nil {
		return ErrUnavailable
	}
	return nil
}

func (s *Store) RemoveAdzuna() error {
	err := s.backend.Delete(s.service, "adzuna")
	if err != nil && !errors.Is(err, ErrNotFound) {
		return ErrUnavailable
	}
	return nil
}

func (s *Store) ImportAdzuna(dir string) error {
	data, _, err := readSettings(dir)
	if err != nil {
		return err
	}
	var raw settingsJSON
	if json.Unmarshal(data, &raw) != nil {
		return ErrInvalidCredentials
	}
	return s.SaveAdzuna(raw.AdzunaAppID, raw.AdzunaAppKey)
}
