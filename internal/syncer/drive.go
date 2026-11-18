package syncer

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// USB drives (or any folder). Each computer keeps one sealed file on the
// drive holding everything it knows, and reads the files the others left.
// Only the paired computers can open a file, and each is signed by the
// computer that wrote it. Nothing is ever written in place: a drive pulled
// out mid-write leaves the previous file intact.
//
//	thynote-sync/drive.json           which drive this is
//	thynote-sync/devices/<id>.bundle  one computer's sealed state
//	thynote-sync/blobs/<id>-<n>.blob  the images and files in notes, sealed

const (
	driveDir    = "thynote-sync"
	bundleMagic = "TNSYNC1\n"
	maxBundle   = 2 << 30
)

type bundleHeader struct {
	Version int       `json:"version"`
	From    string    `json:"from"`
	Keys    []wrapped `json:"keys"`
}

type mediaEntry struct {
	Name string `json:"name"`
	Blob string `json:"blob"`
	Key  []byte `json:"key"`
}

type bundleData struct {
	Records []Record     `json:"records"`
	Media   []mediaEntry `json:"media"`
}

type driveInfo struct {
	ID string `json:"id"`
}

func driveMarker(root string) string { return filepath.Join(root, driveDir, "drive.json") }

// prepareDrive sets a folder up for sync and returns the drive's id.
func prepareDrive(root string) (string, error) {
	if err := os.MkdirAll(filepath.Join(root, driveDir, "devices"), 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(root, driveDir, "blobs"), 0o755); err != nil {
		return "", err
	}
	if id := readDriveID(root); id != "" {
		return id, nil
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	raw, _ := json.Marshal(driveInfo{ID: id})
	return id, writeAtomic(driveMarker(root), func(w io.Writer) error { _, err := w.Write(raw); return err })
}

func readDriveID(root string) string {
	raw, err := os.ReadFile(driveMarker(root))
	if err != nil {
		return ""
	}
	var d driveInfo
	if json.Unmarshal(raw, &d) != nil {
		return ""
	}
	return d.ID
}

// writeAtomic writes a whole file, or leaves what was there untouched.
func writeAtomic(path string, write func(io.Writer) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := write(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// keys is who can open what this computer writes, and who it believes.
type driveKeys struct {
	me    *Identity
	peers []peerData // trusted, this computer excluded
}

func (k driveKeys) signKey(id string) ed25519.PublicKey {
	if id == k.me.ID {
		return k.me.Sign.Public().(ed25519.PublicKey)
	}
	for _, p := range k.peers {
		if p.ID == id {
			if b, err := base64.StdEncoding.DecodeString(p.Sign); err == nil && len(b) == ed25519.PublicKeySize {
				return ed25519.PublicKey(b)
			}
		}
	}
	return nil
}

func writeBundle(path string, k driveKeys, data bundleData) error {
	var plain bytes.Buffer
	zw := gzip.NewWriter(&plain)
	if err := json.NewEncoder(zw).Encode(data); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	fileKey, err := randomKey()
	if err != nil {
		return err
	}
	head := bundleHeader{Version: protocolVersion, From: k.me.ID}
	self, err := wrapKey(fileKey, k.me.ID, k.me.Box.PublicKey())
	if err != nil {
		return err
	}
	head.Keys = append(head.Keys, self)
	for _, p := range k.peers {
		raw, err := base64.StdEncoding.DecodeString(p.Box)
		if err != nil {
			return err
		}
		pub, err := ecdh.X25519().NewPublicKey(raw)
		if err != nil {
			return err
		}
		w, err := wrapKey(fileKey, p.ID, pub)
		if err != nil {
			return err
		}
		head.Keys = append(head.Keys, w)
	}
	hdr, err := json.Marshal(head)
	if err != nil {
		return err
	}
	return writeAtomic(path, func(w io.Writer) error {
		h := sha256.New()
		out := io.MultiWriter(w, h)
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(hdr)))
		for _, part := range [][]byte{[]byte(bundleMagic), size[:], hdr} {
			if _, err := out.Write(part); err != nil {
				return err
			}
		}
		if err := seal(out, &plain, fileKey); err != nil {
			return err
		}
		_, err := w.Write(ed25519.Sign(k.me.Sign, h.Sum(nil)))
		return err
	})
}

// readBundle opens a computer's file, if it's signed by a computer this one
// trusts and sealed to this one.
func readBundle(path string, k driveKeys) (string, *bundleData, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", nil, err
	}
	if fi.Size() > maxBundle {
		return "", nil, errDamaged
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, err
	}
	if len(raw) < len(bundleMagic)+4+ed25519.SignatureSize || string(raw[:len(bundleMagic)]) != bundleMagic {
		return "", nil, errDamaged
	}
	n := len(bundleMagic)
	hdrLen := int(binary.BigEndian.Uint32(raw[n : n+4]))
	n += 4
	if hdrLen <= 0 || n+hdrLen > len(raw)-ed25519.SignatureSize {
		return "", nil, errDamaged
	}
	var head bundleHeader
	if err := json.Unmarshal(raw[n:n+hdrLen], &head); err != nil {
		return "", nil, errDamaged
	}
	pub := k.signKey(head.From)
	if pub == nil {
		return head.From, nil, errUntrusted
	}
	body, sig := raw[:len(raw)-ed25519.SignatureSize], raw[len(raw)-ed25519.SignatureSize:]
	sum := sha256.Sum256(body)
	if !ed25519.Verify(pub, sum[:], sig) {
		return head.From, nil, errDamaged
	}
	i := slices.IndexFunc(head.Keys, func(w wrapped) bool { return w.To == k.me.ID })
	if i < 0 {
		return head.From, nil, errUntrusted
	}
	fileKey, err := unwrapKey(head.Keys[i], k.me.Box)
	if err != nil {
		return head.From, nil, errDamaged
	}
	var plain bytes.Buffer
	if err := open(&plain, bytes.NewReader(body[n+hdrLen:]), fileKey); err != nil {
		return head.From, nil, err
	}
	zr, err := gzip.NewReader(&plain)
	if err != nil {
		return head.From, nil, errDamaged
	}
	var data bundleData
	if err := json.NewDecoder(zr).Decode(&data); err != nil {
		return head.From, nil, errDamaged
	}
	return head.From, &data, nil
}

var errUntrusted = errors.New("from a computer this one doesn't trust")

// syncDrive merges what the other computers left, then leaves this
// computer's own state for them.
func syncDrive(ctx context.Context, root string, st *store, k driveKeys) (Stats, error) {
	var stats Stats
	if _, err := prepareDrive(root); err != nil {
		return stats, err
	}
	dir := filepath.Join(root, driveDir)
	if err := st.scan(ctx); err != nil {
		return stats, err
	}
	entries, err := os.ReadDir(filepath.Join(dir, "devices"))
	if err != nil {
		return stats, err
	}
	known := map[string]mediaEntry{} // files already sealed on the drive
	mine := filepath.Join(dir, "devices", k.me.ID+".bundle")
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".bundle") {
			continue
		}
		path := filepath.Join(dir, "devices", e.Name())
		from, data, err := readBundle(path, k)
		if err != nil {
			continue // another computer's file, or a damaged one: never fatal
		}
		for _, m := range data.Media {
			if fileExists(filepath.Join(dir, "blobs", filepath.Base(m.Blob))) {
				known[m.Name] = m
			}
		}
		if from == k.me.ID {
			continue
		}
		for _, r := range data.Records {
			if !r.Deleted && hashOf(r.Data) != r.Hash {
				return stats, errDamaged
			}
		}
		n, err := st.merge(ctx, data.Records)
		stats.Applied += n
		if err != nil {
			return stats, err
		}
	}
	missing, err := st.missingMedia(ctx)
	if err != nil {
		return stats, err
	}
	for _, name := range missing {
		m, ok := known[name]
		if !ok {
			continue
		}
		if err := importBlob(filepath.Join(dir, "blobs", filepath.Base(m.Blob)), m, st); err == nil {
			stats.Files++
		}
	}
	return stats, exportDrive(ctx, dir, mine, st, k, known)
}

func importBlob(path string, m mediaEntry, st *store) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(open(pw, f, m.Key)) }()
	saved, err := st.media.Save(m.Name, pr)
	pr.CloseWithError(err)
	if err != nil {
		return err
	}
	if filepath.Base(saved.Src) != m.Name {
		return errDamaged
	}
	return nil
}

// exportDrive writes this computer's state, sealing any file not on the
// drive yet, and clears its own files nothing points at any more.
func exportDrive(ctx context.Context, dir, mine string, st *store, k driveKeys, known map[string]mediaEntry) error {
	if err := st.scan(ctx); err != nil {
		return err
	}
	recs, err := st.records(ctx)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(recs))
	var data bundleData
	for key, r := range recs {
		switch {
		case r.pending != nil:
		case r.Deleted:
			data.Records = append(data.Records, *r)
		default:
			keys = append(keys, key)
		}
	}
	content, err := contentOf(ctx, st, recs, keys)
	if err != nil {
		return err
	}
	data.Records = append(data.Records, content...)
	sortForApply(data.Records)

	used, err := st.usedMedia(ctx)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, name := range used {
		m, ok := known[name]
		if !ok {
			if m, err = sealBlob(dir, name, st, k.me.ID); err != nil {
				return err
			}
		}
		keep[filepath.Base(m.Blob)] = true
		data.Media = append(data.Media, m)
	}
	if err := writeBundle(mine, k, data); err != nil {
		return err
	}
	blobs, err := os.ReadDir(filepath.Join(dir, "blobs"))
	if err != nil {
		return err
	}
	for _, b := range blobs {
		if strings.HasPrefix(b.Name(), k.me.ID+"-") && !keep[b.Name()] {
			os.Remove(filepath.Join(dir, "blobs", b.Name()))
		}
	}
	return nil
}

func sealBlob(dir, name string, st *store, self string) (mediaEntry, error) {
	src, ok := st.media.Path(name)
	if !ok {
		return mediaEntry{}, errors.New("a file in a note can't be found")
	}
	f, err := os.Open(src)
	if err != nil {
		return mediaEntry{}, err
	}
	defer f.Close()
	key, err := randomKey()
	if err != nil {
		return mediaEntry{}, err
	}
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return mediaEntry{}, err
	}
	blob := self + "-" + hex.EncodeToString(id) + ".blob"
	err = writeAtomic(filepath.Join(dir, "blobs", blob), func(w io.Writer) error { return seal(w, f, key) })
	return mediaEntry{Name: name, Blob: blob, Key: key}, err
}

// findDrive looks for the drive with this id, wherever it's mounted now.
func findDrive(id, last string) string {
	if last != "" && statQuick(driveMarker(last)) && readDriveID(last) == id {
		return last
	}
	for _, root := range driveRoots() {
		if statQuick(driveMarker(root)) && readDriveID(root) == id {
			return root
		}
	}
	return ""
}

// statQuick checks a path without letting a sleeping drive hold things up.
func statQuick(path string) bool {
	done := make(chan bool, 1)
	go func() {
		_, err := os.Stat(path)
		done <- err == nil
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(2 * time.Second):
		return false
	}
}
