package ollama

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

// Ollama can run on another machine: a desktop with a big GPU at home, a
// server reached over Tailscale, or one behind a reverse proxy with HTTPS.
// The user types what they know ("192.168.1.20", "gaming-pc", "https://
// ollama.example.com") and NormalizeURL makes it an address.

// Where says what kind of machine an address points at, which decides what
// thynote tells the user about where their notes go.
type Where string

const (
	ThisComputer Where = "this-computer"
	LocalNetwork Where = "local-network" // home/office network, or a private VPN like Tailscale
	Internet     Where = "internet"
)

// DefaultPort is Ollama's.
const DefaultPort = "11434"

// NormalizeURL turns what the user typed into a base URL. Without a scheme
// it's http on Ollama's port ("192.168.1.20" → "http://192.168.1.20:11434");
// with one, the address is taken as written (a proxy may serve on 443).
func NormalizeURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return DefaultURL, nil
	}
	hasScheme := strings.Contains(s, "://")
	if !hasScheme {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("that doesn't look like an address. Try an IP like 192.168.1.20, a name like my-pc, or https://ollama.example.com")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("the address must start with http:// or https://")
	}
	if strings.ContainsAny(u.Hostname(), " _") && net.ParseIP(u.Hostname()) == nil {
		return "", errors.New("that host name has characters host names can't have")
	}
	if !hasScheme && u.Port() == "" {
		u.Host = net.JoinHostPort(u.Hostname(), DefaultPort)
	}
	u.User = nil // credentials go in the key field, never in a URL shown on screen
	u.RawQuery, u.Fragment = "", ""
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/api")
	return strings.TrimRight(u.String(), "/"), nil
}

// Locate says where an address points, from the address alone (no network
// lookups: it's called to describe settings).
func Locate(baseURL string) Where {
	u, err := url.Parse(baseURL)
	if err != nil {
		return Internet
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return ThisComputer
	}
	if ip := net.ParseIP(host); ip != nil {
		switch {
		case ip.IsLoopback() || ip.IsUnspecified():
			return ThisComputer
		case ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailnet.Contains(ip):
			return LocalNetwork
		}
		return Internet
	}
	if !strings.Contains(host, ".") { // "gaming-pc": a name on the local network
		return LocalNetwork
	}
	for _, suffix := range []string{".local", ".lan", ".home", ".home.arpa", ".internal", ".ts.net"} {
		if strings.HasSuffix(host, suffix) {
			return LocalNetwork
		}
	}
	return Internet
}

// tailnet is the range Tailscale (and other CGNAT-style VPNs) hand out.
var tailnet = func() *net.IPNet { _, n, _ := net.ParseCIDR("100.64.0.0/10"); return n }()

// Encrypted reports whether traffic to the address is encrypted on the way:
// HTTPS, or a Tailscale address (WireGuard underneath).
func Encrypted(baseURL string) bool {
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	host := strings.ToLower(u.Hostname())
	ip := net.ParseIP(host)
	return strings.HasSuffix(host, ".ts.net") || (ip != nil && tailnet.Contains(ip))
}

// HostOf is the part of the address worth showing: "192.168.1.20:11434".
func HostOf(baseURL string) string {
	if u, err := url.Parse(baseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return baseURL
}
