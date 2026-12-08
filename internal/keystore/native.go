// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

package keystore

import (
	"errors"

	"github.com/zalando/go-keyring"
)

type nativeBackend struct{}

func SystemStore() *Store { return NewStore(nativeBackend{}) }

func (nativeBackend) Get(service, account string) (string, error) {
	value, err := keyring.Get(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		err = ErrNotFound
	}
	return value, err
}

func (nativeBackend) Set(service, account, value string) error {
	return keyring.Set(service, account, value)
}

func (nativeBackend) Delete(service, account string) error {
	err := keyring.Delete(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrNotFound
	}
	return err
}
