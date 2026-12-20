// Package vault keeps locked notes: encrypted with one password, so that
// without it nothing in them can be read. Not the title, the text, the
// history or the files.
//
// A locked note's row in notes stays where it is, but empty (migration 007).
// Everything that reads notes therefore has nothing to leak and needn't know
// about locking. Only what shows a note to its owner asks here instead: Get,
// Save and the version methods stand in for the notes service's and pass
// notes that aren't locked straight through to it.
package vault

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"

	"thynote/internal/media"
	"thynote/internal/notes"
)

var (
	ErrClosed        = errors.New("your locked notes need to be unlocked first")
	ErrWrongPassword = errors.New("that's not the password")
	ErrWrongRecovery = errors.New("that's not the recovery key")
	ErrNoVault       = errors.New("no password has been set yet")
	ErrInUse         = errors.New("a password is already set, and notes are locked with it")
	ErrShort         = errors.New("use at least 8 characters")
)

const (
	format      = 1
	minPassword = 8

	byPassword = "vault key, by password"
	byRecovery = "vault key, by recovery key"
)

type Vault struct {
	db    *sql.DB
	notes *notes.Service
	media *media.Store
	dir   string // sealed files
	plain string // decrypted copies handed to other apps, gone when the vault closes
	now   func() time.Time
	cost  cost

	// OnState, if set, hears when the vault opens or closes.
	OnState func(open bool)

	mu    sync.Mutex        // held while notes are locked, unlocked or saved
	moved map[string]string // note id + file it showed → its own sealed copy

	keyMu sync.Mutex
	key   []byte        // nil while closed
	idle  time.Duration // closes after this long unused; 0 = never
	used  time.Time
}

// New makes the vault for a database. dataDir is where the database is.
func New(db *sql.DB, ns *notes.Service, ms *media.Store, dataDir string) (*Vault, error) {
	v := &Vault{
		db: db, notes: ns, media: ms, now: time.Now, cost: defaultCost,
		dir: filepath.Join(dataDir, "locked"), plain: filepath.Join(dataDir, "opened"),
		moved: map[string]string{},
	}
	return v, os.MkdirAll(v.dir, 0o700)
}

// Status is what the app shows about the vault.
type Status struct {
	Exists bool `json:"exists"` // a password has been set
	Open   bool `json:"open"`
	Locked int  `json:"locked"` // how many notes are locked, the trash included
}

func (v *Vault) Status(ctx context.Context) (Status, error) {
	s := Status{Open: v.isOpen()}
	err := v.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM vault), (SELECT COUNT(*) FROM locked_notes)`).Scan(&s.Exists, &s.Locked)
	return s, err
}

// ---------- the password ----------

// stored is the vault's row.
type stored struct {
	salt                   []byte
	cost                   cost
	byPassword, byRecovery []byte
}

func (v *Vault) load(ctx context.Context) (stored, error) {
	var s stored
	var f int
	err := v.db.QueryRowContext(ctx,
		`SELECT format, salt, kdf_time, kdf_memory, kdf_threads, by_password, by_recovery FROM vault`).
		Scan(&f, &s.salt, &s.cost.time, &s.cost.memory, &s.cost.threads, &s.byPassword, &s.byRecovery)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNoVault
	}
	if err != nil {
		return s, err
	}
	if f != format {
		return s, errors.New("these notes were locked by a newer version of thynote")
	}
	if !s.cost.sane() {
		return s, errors.New("the password's record is damaged")
	}
	return s, nil
}

// passwordBytes makes the same password the same bytes on every keyboard and
// system: an accented letter can be written as one character or as two.
func passwordBytes(p string) string { return norm.NFC.String(p) }

func checkPassword(p string) error {
	if len([]rune(p)) < minPassword {
		return ErrShort
	}
	return nil
}

func (v *Vault) sealWithPassword(key []byte, password string) (salt, sealed []byte) {
	salt = random(16)
	return salt, seal(v.cost.passwordKey(passwordBytes(password), salt), key, byPassword)
}

// Create sets the password and opens the vault. It returns the recovery key,
// which is shown once and kept nowhere. With no note locked it can be used
// again, for starting over with a new password.
func (v *Vault) Create(ctx context.Context, password string) (recovery string, err error) {
	if err := checkPassword(password); err != nil {
		return "", err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if s, err := v.Status(ctx); err != nil {
		return "", err
	} else if s.Exists && s.Locked > 0 {
		return "", ErrInUse
	}
	key := random(keySize)
	salt, sealed := v.sealWithPassword(key, password)
	recovery = newRecoveryKey()
	rk, _ := recoveryKeyOf(recovery)
	_, err = v.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO vault (id, format, salt, kdf_time, kdf_memory, kdf_threads, by_password, by_recovery, created_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)`,
		format, salt, v.cost.time, v.cost.memory, v.cost.threads, sealed, seal(rk, key, byRecovery), v.now().UnixMilli())
	if err != nil {
		return "", err
	}
	v.setKey(key)
	return recovery, nil
}

// Unlock opens the vault.
func (v *Vault) Unlock(ctx context.Context, password string) error {
	key, err := v.keyFor(ctx, password)
	if err != nil {
		return err
	}
	wasOpen := v.isOpen()
	v.setKey(key)
	if !wasOpen {
		v.tidy(ctx)
	}
	return nil
}

func (v *Vault) keyFor(ctx context.Context, password string) ([]byte, error) {
	s, err := v.load(ctx)
	if err != nil {
		return nil, err
	}
	key, err := open(s.cost.passwordKey(passwordBytes(password), s.salt), s.byPassword, byPassword)
	if err != nil {
		return nil, ErrWrongPassword
	}
	return key, nil
}

// ChangePassword replaces the password. Only the vault key is sealed again:
// the notes themselves don't change.
func (v *Vault) ChangePassword(ctx context.Context, old, new string) error {
	if err := checkPassword(new); err != nil {
		return err
	}
	key, err := v.keyFor(ctx, old)
	if err != nil {
		return err
	}
	return v.setPassword(ctx, key, new)
}

// Recover opens the vault with the recovery key and sets a new password.
func (v *Vault) Recover(ctx context.Context, recovery, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	s, err := v.load(ctx)
	if err != nil {
		return err
	}
	rk, ok := recoveryKeyOf(recovery)
	if !ok {
		return ErrWrongRecovery
	}
	key, err := open(rk, s.byRecovery, byRecovery)
	if err != nil {
		return ErrWrongRecovery
	}
	if err := v.setPassword(ctx, key, password); err != nil {
		return err
	}
	v.setKey(key)
	return nil
}

func (v *Vault) setPassword(ctx context.Context, key []byte, password string) error {
	salt, sealed := v.sealWithPassword(key, password)
	_, err := v.db.ExecContext(ctx,
		`UPDATE vault SET salt = ?, kdf_time = ?, kdf_memory = ?, kdf_threads = ?, by_password = ?`,
		salt, v.cost.time, v.cost.memory, v.cost.threads, sealed)
	return err
}

// NewRecoveryKey replaces the recovery key; the old one stops working.
func (v *Vault) NewRecoveryKey(ctx context.Context, password string) (string, error) {
	key, err := v.keyFor(ctx, password)
	if err != nil {
		return "", err
	}
	recovery := newRecoveryKey()
	rk, _ := recoveryKeyOf(recovery)
	_, err = v.db.ExecContext(ctx, `UPDATE vault SET by_recovery = ?`, seal(rk, key, byRecovery))
	return recovery, err
}

// ---------- open and closed ----------

func (v *Vault) setKey(key []byte) {
	v.keyMu.Lock()
	clear(v.key)
	v.key, v.used = key, v.clock()
	v.keyMu.Unlock()
	if v.OnState != nil {
		v.OnState(true)
	}
}

// Close forgets the key, and deletes decrypted copies made for other apps.
func (v *Vault) Close() {
	v.keyMu.Lock()
	was := v.key != nil
	clear(v.key)
	v.key = nil
	v.keyMu.Unlock()
	v.clearOpened()
	if was {
		v.mu.Lock()
		clear(v.moved)
		v.mu.Unlock()
		if v.OnState != nil {
			v.OnState(false)
		}
	}
}

// clock drops Go's monotonic reading: that one can stand still while the
// computer sleeps, and sleeping must count as being away.
func (v *Vault) clock() time.Time { return v.now().Round(0) }

func (v *Vault) expired() bool { return v.idle > 0 && v.clock().Sub(v.used) >= v.idle }

func (v *Vault) isOpen() bool {
	v.keyMu.Lock()
	defer v.keyMu.Unlock()
	return v.key != nil && !v.expired()
}

// vaultKey is the caller's own copy of the key, while the vault is open.
func (v *Vault) vaultKey() ([]byte, error) {
	v.keyMu.Lock()
	defer v.keyMu.Unlock()
	if v.key == nil || v.expired() {
		return nil, ErrClosed
	}
	return append([]byte(nil), v.key...), nil
}

// Touch says the app is being used, which puts off closing by itself.
func (v *Vault) Touch() {
	v.keyMu.Lock()
	if !v.expired() {
		v.used = v.clock()
	}
	v.keyMu.Unlock()
}

// CloseAfter sets how long the vault stays open unused; 0 is until it's
// closed by hand or the app quits.
func (v *Vault) CloseAfter(d time.Duration) {
	v.keyMu.Lock()
	v.idle = d
	v.keyMu.Unlock()
}

// Run closes the vault when it's been unused too long, until ctx ends. It
// first finishes what an earlier session may have left undone.
func (v *Vault) Run(ctx context.Context) {
	v.clearOpened()
	v.sweep(ctx)
	v.finishScrub(ctx)
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			v.keyMu.Lock()
			due := v.key != nil && v.expired()
			v.keyMu.Unlock()
			if due {
				v.Close()
			}
		}
	}
}
