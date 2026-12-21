package server

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/Autumn-27/artex/agent"
)

// llmEndpoint is the provider/address/proxy tuple a stored API key belongs to.
// Stored keys may only be reused against the exact endpoint they were saved for:
// sending them to a request-supplied URL would hand the secret to that host.
type llmEndpoint struct {
	provider string
	baseURL  string
	proxy    string
}

func normalizeLLMEndpoint(provider, baseURL, proxy string) llmEndpoint {
	cfg := agent.ConfigFrom(provider, "", baseURL, "", proxy)
	return llmEndpointOfConfig(cfg)
}

func llmEndpointOfConfig(cfg agent.Config) llmEndpoint {
	return llmEndpoint{provider: cfg.Provider(), baseURL: cfg.BaseURL, proxy: cfg.Proxy}
}

func (e llmEndpoint) equal(other llmEndpoint) bool {
	return e.provider == other.provider && e.baseURL == other.baseURL && e.proxy == other.proxy
}

func blockedDialIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast()
}

// safeLLMTransport builds an outbound transport that refuses cloud-metadata/
// link-local/multicast destinations while still allowing local/LAN model servers.
func safeLLMTransport(proxy string) (*http.Transport, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	dialer.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); blockedDialIP(ip) {
			return fmt.Errorf("blocked non-routable destination %s", host)
		}
		return nil
	}
	transport.DialContext = dialer.DialContext
	if p := strings.TrimSpace(proxy); p != "" {
		pu, err := url.Parse(p)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy %q: %w", proxy, err)
		}
		switch pu.Scheme {
		case "http", "https", "socks5":
		default:
			return nil, fmt.Errorf("unsupported proxy scheme %q", pu.Scheme)
		}
		transport.Proxy = http.ProxyURL(pu)
	}
	return transport, nil
}
