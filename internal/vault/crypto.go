package vault

import (
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

// The keys, from the top:
//
//	password ─ Argon2id ─┐
//	recovery key ─ HKDF ─┴─ each unseals ─► vault key (random)
//	                                          └─ unseals ─► a note's key (random)
//	                                                          └─ HKDF ─► text, versions, each file
//
// Everything is sealed with XChaCha20-Poly1305: 256-bit keys, which quantum
// computers don't threaten, and random nonces long enough to never repeat.
// What a sealed value is for is authenticated with it, so one can't be passed
// off as another (a note's text as a different note's, say).

const keySize = chacha20poly1305.KeySize

// cost is how hard guessing a password is made. Stored with the vault, so it
// can be raised later without breaking existing ones.
type cost struct {
	time, memory uint32 // memory in KiB
	threads      uint8
}

var defaultCost = cost{time: 3, memory: 128 * 1024, threads: 4}

// sane bounds what a stored cost may ask for: a tampered file must neither
// crash the app nor quietly weaken the next password.
func (c cost) sane() bool {
	return c.time >= 1 && c.time <= 20 && c.memory >= 8 && c.memory <= 2*1024*1024 && c.threads >= 1 && c.threads <= 64
}

func (c cost) passwordKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, c.time, c.memory, c.threads, keySize)
}

var errSealed = errors.New("couldn't be decrypted")

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails: the program stops if the system has no randomness
	return b
}

func subkey(key []byte, purpose string) []byte {
	k, err := hkdf.Key(sha256.New, key, nil, "thynote locked notes v1: "+purpose, keySize)
	if err != nil {
		panic(err) // only for impossible key lengths
	}
	return k
}

func newAEAD(key []byte) cipher.AEAD {
	a, err := chacha20poly1305.NewX(key)
	if err != nil {
		panic(err) // only for a wrong key length, which is a bug
	}
	return a
}

// seal encrypts plain. what says what it is, and must match to open it.
func seal(key, plain []byte, what string) []byte {
	nonce := random(chacha20poly1305.NonceSizeX)
	return newAEAD(key).Seal(nonce, nonce, plain, []byte(what))
}

func open(key, sealed []byte, what string) ([]byte, error) {
	if len(sealed) < chacha20poly1305.NonceSizeX {
		return nil, errSealed
	}
	n := chacha20poly1305.NonceSizeX
	plain, err := newAEAD(key).Open(nil, sealed[:n], sealed[n:], []byte(what))
	if err != nil {
		return nil, errSealed
	}
	return plain, nil
}

// Recovery keys are 200 random bits, written without easily confused letters:
// ABCDE-FGH23-… (eight groups of five).
var recoveryText = base32.NewEncoding("ABCDEFGHJKLMNPQRSTUVWXYZ23456789").WithPadding(base32.NoPadding)

const recoveryBytes = 25

func newRecoveryKey() string {
	s := recoveryText.EncodeToString(random(recoveryBytes))
	var groups []string
	for ; len(s) > 0; s = s[5:] {
		groups = append(groups, s[:5])
	}
	return strings.Join(groups, "-")
}

// recoveryKeyOf reads a recovery key as typed: any case, spaces or dashes.
func recoveryKeyOf(s string) ([]byte, bool) {
	s = strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(s))
	b, err := recoveryText.DecodeString(s)
	if err != nil || len(b) != recoveryBytes {
		return nil, false
	}
	return subkey(b, "recovery key"), true
}
