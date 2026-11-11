// Package secrets keeps API keys in the OS credential store (Windows
// Credential Manager, macOS Keychain, Secret Service on Linux), never in
// the database.
package secrets

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const service = "thynote"

type Store interface {
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
}

type Keyring struct{}

func (Keyring) Get(name string) (string, error) {
	v, err := keyring.Get(service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return v, err
}

func (Keyring) Set(name, value string) error {
	if value == "" {
		return Keyring{}.Delete(name)
	}
	return keyring.Set(service, name, value)
}

func (Keyring) Delete(name string) error {
	err := keyring.Delete(service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// Memory is an in-process store for tests and evals.
type Memory map[string]string

func (m Memory) Get(name string) (string, error) { return m[name], nil }
func (m Memory) Set(name, value string) error    { m[name] = value; return nil }
func (m Memory) Delete(name string) error        { delete(m, name); return nil }
