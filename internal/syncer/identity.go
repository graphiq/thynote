package syncer

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thynote/internal/secrets"
)

// Identity is this computer's keys: one proves who it is, one lets USB
// bundles be sealed to it. Private keys live in the OS credential store and
// never leave this computer, not even in a backup.
type Identity struct {
	ID   string
	Name string
	Sign ed25519.PrivateKey
	Box  *ecdh.PrivateKey
}

type storedIdentity struct {
	Sign string `json:"sign"`
	Box  string `json:"box"`
}

// secretName is per database, so two profiles on one computer (and any test
// profile) never share an identity.
func secretName(dbPath string) string {
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		abs = dbPath
	}
	sum := sha256.Sum256([]byte(strings.ToLower(abs)))
	return "sync-identity-" + hex.EncodeToString(sum[:6])
}

// loadIdentity returns this computer's identity, or nil if it has none.
func loadIdentity(s secrets.Store, dbPath string) (*Identity, error) {
	raw, err := s.Get(secretName(dbPath))
	if err != nil || raw == "" {
		return nil, err
	}
	var st storedIdentity
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(st.Sign)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("this computer's sync key is damaged")
	}
	box, err := base64.StdEncoding.DecodeString(st.Box)
	if err != nil {
		return nil, err
	}
	key, err := ecdh.X25519().NewPrivateKey(box)
	if err != nil {
		return nil, err
	}
	return newIdentity(ed25519.NewKeyFromSeed(seed), key), nil
}

// createIdentity makes this computer's keys, the first time it syncs.
func createIdentity(s secrets.Store, dbPath string) (*Identity, error) {
	_, sign, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	box, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(storedIdentity{
		Sign: base64.StdEncoding.EncodeToString(sign.Seed()),
		Box:  base64.StdEncoding.EncodeToString(box.Bytes()),
	})
	if err != nil {
		return nil, err
	}
	if err := s.Set(secretName(dbPath), string(raw)); err != nil {
		return nil, fmt.Errorf("save this computer's sync key: %w", err)
	}
	return newIdentity(sign, box), nil
}

func newIdentity(sign ed25519.PrivateKey, box *ecdh.PrivateKey) *Identity {
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "This computer"
	}
	return &Identity{ID: deviceID(sign.Public().(ed25519.PublicKey)), Name: name, Sign: sign, Box: box}
}

// deviceID is derived from the public key, so an id can't be claimed by
// anyone without the matching private key.
func deviceID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:12])
}

func (id *Identity) peerData() peerData {
	return peerData{
		ID: id.ID, Name: id.Name,
		Sign: base64.StdEncoding.EncodeToString(id.Sign.Public().(ed25519.PublicKey)),
		Box:  base64.StdEncoding.EncodeToString(id.Box.PublicKey().Bytes()),
	}
}

// certificate is a self-signed TLS certificate for this computer's key.
// Trust never comes from the certificate itself: peers pin the public key.
func (id *Identity) certificate() (tls.Certificate, error) {
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "thynote"},
		NotBefore:    time.Unix(0, 0),
		NotAfter:     time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, id.Sign.Public(), id.Sign)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: id.Sign}, nil
}

// presented is the public key on the far side of a TLS connection.
func presented(cs tls.ConnectionState) (ed25519.PublicKey, error) {
	if len(cs.PeerCertificates) != 1 {
		return nil, errors.New("the other computer didn't identify itself")
	}
	pub, ok := cs.PeerCertificates[0].PublicKey.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("the other computer's key isn't valid")
	}
	return pub, nil
}

const (
	protoSync = "thynote-sync/1"
	protoPair = "thynote-pair/1"
)

// tlsConfig allows any certificate through the handshake; verify decides who
// is trusted once the key is known.
func (id *Identity) tlsConfig(protos []string, verify func(tls.ConnectionState) error) (*tls.Config, error) {
	cert, err := id.certificate()
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates:       []tls.Certificate{cert},
		MinVersion:         tls.VersionTLS13,
		NextProtos:         protos,
		ClientAuth:         tls.RequireAnyClientCert,
		InsecureSkipVerify: true, // the certificate chain means nothing here; VerifyConnection pins the key
		VerifyConnection:   verify,
	}, nil
}
