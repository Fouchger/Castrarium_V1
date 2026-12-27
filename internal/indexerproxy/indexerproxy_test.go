package indexerproxy

import (
	"net/http"
	"testing"
)

func TestTransportNilConfig(t *testing.T) {
	var cfg *Config
	rt, err := cfg.Transport()
	if err != nil {
		t.Fatalf("Transport: %v", err)
	}
	if rt != nil {
		t.Errorf("expected a nil transport for a nil config, got %v", rt)
	}
}

func TestTransportHTTP(t *testing.T) {
	cfg := &Config{Type: TypeHTTP, Host: "proxy.example.test", Port: 8080, Username: "u", Password: "p"}
	rt, err := cfg.Transport()
	if err != nil {
		t.Fatalf("Transport: %v", err)
	}
	transport, ok := rt.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", rt)
	}
	req, _ := http.NewRequest(http.MethodGet, "http://example.test/", nil)
	proxyURL, err := transport.Proxy(req)
	if err != nil {
		t.Fatalf("Proxy: %v", err)
	}
	if proxyURL.Host != "proxy.example.test:8080" {
		t.Errorf("proxy host = %q, want proxy.example.test:8080", proxyURL.Host)
	}
	if proxyURL.User.String() != "u:p" {
		t.Errorf("proxy userinfo = %q, want u:p", proxyURL.User.String())
	}
}

func TestTransportSocks5(t *testing.T) {
	cfg := &Config{Type: TypeSocks5, Host: "proxy.example.test", Port: 1080}
	rt, err := cfg.Transport()
	if err != nil {
		t.Fatalf("Transport: %v", err)
	}
	transport, ok := rt.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", rt)
	}
	if transport.DialContext == nil && transport.Dial == nil {
		t.Error("expected a dialer to be set for a socks5 config")
	}
}

func TestTransportUnknownType(t *testing.T) {
	cfg := &Config{Type: "wat", Host: "h", Port: 1}
	if _, err := cfg.Transport(); err == nil {
		t.Error("expected an error for an unknown proxy type")
	}
}

func TestPlaywrightProxy(t *testing.T) {
	var nilCfg *Config
	if got := nilCfg.PlaywrightProxy(); got.Server != "" {
		t.Errorf("nil config: Server = %q, want empty", got.Server)
	}

	cfg := &Config{Type: TypeSocks5, Host: "h", Port: 1080, Username: "u", Password: "p"}
	got := cfg.PlaywrightProxy()
	if got.Server != "socks5://h:1080" {
		t.Errorf("Server = %q, want socks5://h:1080", got.Server)
	}
	if got.Username != "u" || got.Password != "p" {
		t.Errorf("Username/Password = %q/%q, want u/p", got.Username, got.Password)
	}
}
