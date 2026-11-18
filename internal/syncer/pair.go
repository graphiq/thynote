package syncer

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Pairing introduces two computers once, using a short code the user carries
// between them. The code never travels: each side proves it knows the code,
// and the proof is tied to this exact encrypted connection, so anyone sitting
// in the middle has a different connection and their proof fails.

const (
	pairLifetime = 5 * time.Minute
	pairAttempts = 5
	codeLetters  = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

// ErrBadCode means the code didn't match on the other computer.
var ErrBadCode = errors.New("that code doesn't match. Check it on the other computer")

func newCode() (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var out strings.Builder
	for i, c := range b {
		if i == 5 {
			out.WriteByte('-')
		}
		out.WriteByte(codeLetters[int(c)%len(codeLetters)])
	}
	return out.String(), nil
}

// normalCode forgives how a code was typed: case, spaces, dashes, and letters
// that look like digits.
func normalCode(s string) string {
	s = strings.ToUpper(s)
	s = strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1", "U", "V").Replace(s)
	return s
}

type pairHello struct {
	Device peerData `json:"device"`
	Proof  []byte   `json:"proof"`
}

type pairReply struct {
	OK     bool     `json:"ok"`
	Device peerData `json:"device"`
	Proof  []byte   `json:"proof"`
}

// proof shows knowledge of the code for this connection and these two keys.
func proof(code, role string, exporter []byte, first, second ed25519.PublicKey) []byte {
	key := argon2.IDKey([]byte(normalCode(code)), exporter[:16], 1, 32*1024, 2, 32)
	m := hmac.New(sha256.New, key)
	m.Write([]byte(role))
	m.Write(exporter)
	m.Write(first)
	m.Write(second)
	return m.Sum(nil)
}

func channelBinding(c *tls.Conn) ([]byte, error) {
	cs := c.ConnectionState()
	return cs.ExportKeyingMaterial("thynote pair v1", nil, 32)
}

// checkDevice confirms the details a computer sent belong to the key it
// connected with.
func checkDevice(d peerData, pub ed25519.PublicKey) error {
	if d.ID != deviceID(pub) || d.Sign != base64.StdEncoding.EncodeToString(pub) || d.Box == "" {
		return errors.New("the other computer's details don't match its key")
	}
	return nil
}

// answerPair is the side showing the code. It reports the computer that
// joined, or ErrBadCode.
func answerPair(c *tls.Conn, me *Identity, code string) (peerData, error) {
	w := wire{c}
	theirs, err := presented(c.ConnectionState())
	if err != nil {
		return peerData{}, err
	}
	bind, err := channelBinding(c)
	if err != nil {
		return peerData{}, err
	}
	mine := me.Sign.Public().(ed25519.PublicKey)
	var h pairHello
	if err := w.recv(&h); err != nil {
		return peerData{}, err
	}
	if checkDevice(h.Device, theirs) != nil || !hmac.Equal(h.Proof, proof(code, "join", bind, theirs, mine)) {
		w.send(pairReply{})
		return peerData{}, ErrBadCode
	}
	err = w.send(pairReply{OK: true, Device: me.peerData(), Proof: proof(code, "host", bind, mine, theirs)})
	return h.Device, err
}

// joinPair is the side typing the code.
func joinPair(ctx context.Context, addr string, me *Identity, code string) (peerData, error) {
	cfg, err := me.tlsConfig([]string{protoPair}, func(tls.ConnectionState) error { return nil })
	if err != nil {
		return peerData{}, err
	}
	dial := tls.Dialer{NetDialer: &net.Dialer{Timeout: 4 * time.Second}, Config: cfg}
	nc, err := dial.DialContext(ctx, "tcp", addr)
	if err != nil {
		return peerData{}, err
	}
	defer nc.Close()
	c := nc.(*tls.Conn)
	w := wire{c}
	theirs, err := presented(c.ConnectionState())
	if err != nil {
		return peerData{}, err
	}
	bind, err := channelBinding(c)
	if err != nil {
		return peerData{}, err
	}
	mine := me.Sign.Public().(ed25519.PublicKey)
	if err := w.send(pairHello{Device: me.peerData(), Proof: proof(code, "join", bind, mine, theirs)}); err != nil {
		return peerData{}, err
	}
	var r pairReply
	if err := w.recv(&r); err != nil {
		return peerData{}, err
	}
	if !r.OK || !hmac.Equal(r.Proof, proof(code, "host", bind, theirs, mine)) {
		return peerData{}, ErrBadCode
	}
	if err := checkDevice(r.Device, theirs); err != nil {
		return peerData{}, err
	}
	return r.Device, nil
}
