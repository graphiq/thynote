package syncer

import (
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
)

// Encryption for what's left on a USB drive. Everything uses
// XChaCha20-Poly1305: data in authenticated chunks whose order and ending
// are protected, so a file cut short or spliced together is refused.

const chunkSize = 1 << 20

var errDamaged = errors.New("the file on the drive is damaged or was changed")

// chunkNonce numbers a chunk; the top bit marks the last one.
func chunkNonce(prefix []byte, n uint64, last bool) []byte {
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	copy(nonce, prefix)
	if last {
		n |= 1 << 63
	}
	binary.BigEndian.PutUint64(nonce[16:], n)
	return nonce
}

// seal encrypts r to w under key.
func seal(w io.Writer, r io.Reader, key []byte) error {
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return err
	}
	prefix := make([]byte, 16)
	if _, err := rand.Read(prefix); err != nil {
		return err
	}
	if _, err := w.Write(prefix); err != nil {
		return err
	}
	cur, next := make([]byte, chunkSize), make([]byte, chunkSize)
	n, err := io.ReadFull(r, cur)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	var count uint64
	for {
		m, rerr := io.ReadFull(r, next)
		if rerr != nil && rerr != io.EOF && rerr != io.ErrUnexpectedEOF {
			return rerr
		}
		last := m == 0
		if err := writeChunk(w, aead, prefix, count, last, cur[:n]); err != nil {
			return err
		}
		if last {
			return nil
		}
		count++
		cur, next, n = next, cur, m
	}
}

func writeChunk(w io.Writer, aead cipher.AEAD, prefix []byte, n uint64, last bool, plain []byte) error {
	ct := aead.Seal(nil, chunkNonce(prefix, n, last), plain, nil)
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(ct)))
	if _, err := w.Write(size[:]); err != nil {
		return err
	}
	_, err := w.Write(ct)
	return err
}

// open decrypts what seal wrote, and fails if anything was altered or cut.
func open(w io.Writer, r io.Reader, key []byte) error {
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return err
	}
	prefix := make([]byte, 16)
	if _, err := io.ReadFull(r, prefix); err != nil {
		return errDamaged
	}
	var size [4]byte
	for n := uint64(0); ; n++ {
		if _, err := io.ReadFull(r, size[:]); err != nil {
			return errDamaged // ended before the chunk marked last
		}
		l := binary.BigEndian.Uint32(size[:])
		if l < uint32(aead.Overhead()) || l > chunkSize+uint32(aead.Overhead()) {
			return errDamaged
		}
		ct := make([]byte, l)
		if _, err := io.ReadFull(r, ct); err != nil {
			return errDamaged
		}
		if plain, err := aead.Open(nil, chunkNonce(prefix, n, false), ct, nil); err == nil {
			if _, err := w.Write(plain); err != nil {
				return err
			}
			continue
		}
		plain, err := aead.Open(nil, chunkNonce(prefix, n, true), ct, nil)
		if err != nil {
			return errDamaged
		}
		_, err = w.Write(plain)
		return err
	}
}

// wrapped is a file key sealed to one computer's public key.
type wrapped struct {
	To  string `json:"to"`
	Eph []byte `json:"eph"`
	Key []byte `json:"key"`
}

func wrapKey(fileKey []byte, peerID string, peer *ecdh.PublicKey) (wrapped, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return wrapped{}, err
	}
	shared, err := eph.ECDH(peer)
	if err != nil {
		return wrapped{}, err
	}
	aead, err := wrapCipher(shared, eph.PublicKey().Bytes(), peer.Bytes())
	if err != nil {
		return wrapped{}, err
	}
	nonce := make([]byte, aead.NonceSize()) // the key is used exactly once
	return wrapped{To: peerID, Eph: eph.PublicKey().Bytes(), Key: aead.Seal(nil, nonce, fileKey, nil)}, nil
}

func unwrapKey(w wrapped, me *ecdh.PrivateKey) ([]byte, error) {
	eph, err := ecdh.X25519().NewPublicKey(w.Eph)
	if err != nil {
		return nil, err
	}
	shared, err := me.ECDH(eph)
	if err != nil {
		return nil, err
	}
	aead, err := wrapCipher(shared, w.Eph, me.PublicKey().Bytes())
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, make([]byte, aead.NonceSize()), w.Key, nil)
}

func wrapCipher(shared, eph, to []byte) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, shared, append(append([]byte{}, eph...), to...), "thynote sync wrap v1", chacha20poly1305.KeySize)
	if err != nil {
		return nil, err
	}
	return chacha20poly1305.New(key)
}

func randomKey() ([]byte, error) {
	k := make([]byte, chacha20poly1305.KeySize)
	_, err := rand.Read(k)
	return k, err
}
