package syncer

import (
	"context"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Finding paired computers on the local network. Each computer announces
// itself on a multicast group. An announcement carries no name or id, only
// tags that a computer sharing a secret with the sender can recognise, so
// people on a café's Wi-Fi learn nothing about who is on it.

const (
	beaconGroup = "239.255.84.78:47825"
	beaconEvery = 10 * time.Second
)

type beacon struct {
	Version  int      `json:"v"`
	Instance string   `json:"i"`
	Port     int      `json:"p"`
	Nonce    string   `json:"n"`
	Tags     []string `json:"t,omitempty"`
	Pairing  bool     `json:"pair,omitempty"`
}

// pairSecret is known only to these two computers.
func pairSecret(me *ecdh.PrivateKey, boxB64 string) []byte {
	raw, err := base64.StdEncoding.DecodeString(boxB64)
	if err != nil {
		return nil
	}
	pub, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil
	}
	shared, err := me.ECDH(pub)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(append([]byte("thynote sync beacon v1"), shared...))
	return sum[:]
}

func beaconTag(secret []byte, nonce string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(nonce))
	return hex.EncodeToString(m.Sum(nil)[:8])
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// multicastInterfaces are the networks worth announcing on.
func multicastInterfaces() []net.Interface {
	all, err := net.Interfaces()
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(all, func(i net.Interface) bool {
		return i.Flags&net.FlagUp == 0 || i.Flags&net.FlagMulticast == 0 || i.Flags&net.FlagLoopback != 0
	})
}

func (e *Engine) discover(ctx context.Context) {
	group, err := net.ResolveUDPAddr("udp4", beaconGroup)
	if err != nil {
		return
	}
	for _, ifi := range multicastInterfaces() {
		c, err := net.ListenMulticastUDP("udp4", &ifi, group)
		if err != nil {
			continue
		}
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			go func() { <-ctx.Done(); c.Close() }()
			buf := make([]byte, 8192)
			for {
				n, src, err := c.ReadFromUDP(buf)
				if err != nil {
					return
				}
				var b beacon
				if json.Unmarshal(buf[:n], &b) == nil {
					e.heard(b, src.IP)
				}
			}
		}()
	}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		t := time.NewTicker(beaconEvery)
		defer t.Stop()
		for {
			e.announce(group)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-e.announceNow:
			}
		}
	}()
}

func (e *Engine) announce(group *net.UDPAddr) {
	b := e.makeBeacon()
	if len(b.Tags) == 0 && !b.Pairing {
		return // nobody to be found by
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return
	}
	for _, ifi := range multicastInterfaces() {
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			c, err := net.DialUDP("udp4", &net.UDPAddr{IP: ipn.IP}, group)
			if err != nil {
				continue
			}
			c.Write(raw)
			c.Close()
		}
	}
}

// Many networks (campus, office, some home routers) silently drop multicast.
// Then thynote looks for its own port on the computers next to this one, on
// private networks only, and only when it has someone to find. The connection
// itself proves who's who: anything else that answers is ignored.

// nearbyHosts lists the other addresses on this computer's private /24s.
func nearbyHosts(includeSelf bool) []string {
	var out []string
	for _, ip := range localAddresses() {
		v4 := net.ParseIP(ip).To4()
		if v4 == nil || !v4.IsPrivate() {
			continue
		}
		for i := 1; i < 255; i++ {
			host := net.IPv4(v4[0], v4[1], v4[2], byte(i)).String()
			if includeSelf || host != ip {
				out = append(out, host)
			}
		}
	}
	return out
}

// probe returns the hosts with something listening on port.
func probe(ctx context.Context, hosts []string, port int) []string {
	var mu sync.Mutex
	var found []string
	var wg sync.WaitGroup
	slots := make(chan struct{}, 64)
	d := net.Dialer{Timeout: 600 * time.Millisecond}
	for _, h := range hosts {
		slots <- struct{}{}
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			defer func() { <-slots }()
			addr := net.JoinHostPort(h, strconv.Itoa(port))
			c, err := d.DialContext(ctx, "tcp4", addr)
			if err != nil {
				return
			}
			c.Close()
			mu.Lock()
			found = append(found, addr)
			mu.Unlock()
		}(h)
	}
	wg.Wait()
	return found
}

// localAddresses are the addresses another computer could reach this one on.
func localAddresses() []string {
	var out []string
	for _, ifi := range multicastInterfaces() {
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLinkLocalUnicast() {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}
