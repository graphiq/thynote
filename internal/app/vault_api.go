package app

import (
	"time"

	"thynote/internal/vault"
)

// VaultAPI locks notes and opens locked ones. While the vault is open, a
// locked note is read and saved through NotesAPI like any other.
type VaultAPI struct{ a *App }

func (v *VaultAPI) Status() (vault.Status, error) { return v.a.vault.Status(v.a.ctx) }

// Create sets the password and returns the recovery key, the only time it's
// ever shown.
func (v *VaultAPI) Create(password string) (string, error) {
	return v.a.vault.Create(v.a.ctx, password)
}

func (v *VaultAPI) Unlock(password string) error { return v.a.vault.Unlock(v.a.ctx, password) }

// Close locks everything again, right now.
func (v *VaultAPI) Close() { v.a.vault.Close() }

// Touch says someone is using the app, which puts off locking by itself.
func (v *VaultAPI) Touch() { v.a.vault.Touch() }

func (v *VaultAPI) ChangePassword(old, new string) error {
	return v.a.vault.ChangePassword(v.a.ctx, old, new)
}

// Recover opens the vault with the recovery key and sets a new password.
func (v *VaultAPI) Recover(recovery, password string) error {
	return v.a.vault.Recover(v.a.ctx, recovery, password)
}

// NewRecoveryKey replaces the recovery key and returns the new one.
func (v *VaultAPI) NewRecoveryKey(password string) (string, error) {
	return v.a.vault.NewRecoveryKey(v.a.ctx, password)
}

// Titles is the real title of each locked note by id; empty while closed.
func (v *VaultAPI) Titles() (map[string]string, error) { return v.a.vault.Titles(v.a.ctx) }

// Lock encrypts a note. A request the assistant is still working on may be
// holding the note's text, so it has to finish first.
func (v *VaultAPI) Lock(id string) (vault.Locked, error) {
	busy := false
	v.a.runs.Range(func(any, any) bool { busy = true; return false })
	if busy {
		return vault.Locked{}, &userError{"Decim is still working. Lock the note when it's done."}
	}
	return v.a.vault.Lock(v.a.ctx, id)
}

// Remove turns a locked note back into an ordinary one.
func (v *VaultAPI) Remove(id string) error { return v.a.vault.Remove(v.a.ctx, id) }

func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }
