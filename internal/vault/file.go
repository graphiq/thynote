package vault

import (
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"io"
	"os"

	"golang.org/x/crypto/chacha20poly1305"
)

// Sealed files: a random prefix, then the content in 1 MB pieces, each
// encrypted and authenticated on its own so a video can be played from the
// middle. A piece's number is part of its nonce and the last one is marked,
// so pieces can't be reordered, swapped or cut off unnoticed.

const (
	pieceSize  = 1 << 20
	prefixSize = 16
	tagSize    = chacha20poly1305.Overhead
)

func pieceNonce(prefix []byte, n uint64, last bool) []byte {
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	copy(nonce, prefix)
	if last {
		n |= 1 << 63
	}
	binary.BigEndian.PutUint64(nonce[prefixSize:], n)
	return nonce
}

func sealFile(w io.Writer, r io.Reader, key []byte) error {
	aead := newAEAD(key)
	prefix := random(prefixSize)
	if _, err := w.Write(prefix); err != nil {
		return err
	}
	cur, next := make([]byte, pieceSize), make([]byte, pieceSize)
	n, err := readFull(r, cur)
	if err != nil {
		return err
	}
	for i := uint64(0); ; i++ {
		m := 0
		if n == pieceSize { // a short piece is always the last
			if m, err = readFull(r, next); err != nil {
				return err
			}
		}
		last := m == 0
		if _, err := w.Write(aead.Seal(nil, pieceNonce(prefix, i, last), cur[:n], nil)); err != nil {
			return err
		}
		if last {
			return nil
		}
		cur, next, n = next, cur, m
	}
}

// readFull fills b; reaching the end early isn't an error.
func readFull(r io.Reader, b []byte) (int, error) {
	n, err := io.ReadFull(r, b)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		err = nil
	}
	return n, err
}

// sealedFile reads a sealed file, from anywhere in it (io.ReadSeeker).
type sealedFile struct {
	f      *os.File
	aead   cipher.AEAD
	prefix []byte
	pieces int64
	size   int64 // of the content
	pos    int64
	at     int64 // the piece held in buf; -1 for none
	buf    []byte
}

func openSealedFile(path string, key []byte) (*sealedFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	s := &sealedFile{f: f, aead: newAEAD(key), prefix: make([]byte, prefixSize), at: -1}
	fi, err := f.Stat()
	if err == nil {
		_, err = io.ReadFull(f, s.prefix)
	}
	if err != nil {
		f.Close()
		return nil, errSealed
	}
	body := fi.Size() - prefixSize
	s.pieces = (body + pieceSize + tagSize - 1) / (pieceSize + tagSize)
	s.size = body - s.pieces*tagSize
	if s.pieces < 1 || s.size < 0 {
		f.Close()
		return nil, errSealed
	}
	// The last piece proves where the file ends, so its size can be trusted.
	if err := s.load(s.pieces - 1); err != nil {
		f.Close()
		return nil, err
	}
	return s, nil
}

func (s *sealedFile) load(i int64) error {
	if i == s.at {
		return nil
	}
	ct := make([]byte, pieceSize+tagSize)
	n, err := s.f.ReadAt(ct, prefixSize+i*(pieceSize+tagSize))
	if err != nil && err != io.EOF {
		return err
	}
	plain, err := s.aead.Open(ct[:0], pieceNonce(s.prefix, uint64(i), i == s.pieces-1), ct[:n], nil)
	if err != nil {
		return errSealed
	}
	s.at, s.buf = i, plain
	return nil
}

func (s *sealedFile) Read(p []byte) (int, error) {
	if s.pos >= s.size {
		return 0, io.EOF
	}
	if err := s.load(s.pos / pieceSize); err != nil {
		return 0, err
	}
	n := copy(p, s.buf[s.pos%pieceSize:])
	s.pos += int64(n)
	return n, nil
}

func (s *sealedFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += s.pos
	case io.SeekEnd:
		offset += s.size
	}
	if offset < 0 {
		return 0, errors.New("seek before the start of the file")
	}
	s.pos = offset
	return offset, nil
}

func (s *sealedFile) Close() error { return s.f.Close() }
