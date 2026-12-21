package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/notify"
	"github.com/golang-jwt/jwt/v5"
)

func TestVerifyJWTRejectsOtherHMACAlgorithms(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	good, err := signJWT(key)
	if err != nil {
		t.Fatalf("signJWT: %v", err)
	}
	if !verifyJWT(good, key) {
		t.Fatal("HS256 token should verify")
	}
	other, err := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.RegisteredClaims{Subject: "ARTEX"}).SignedString(key)
	if err != nil {
		t.Fatalf("sign HS512: %v", err)
	}
	if verifyJWT(other, key) {
		t.Fatal("HS512 token must be rejected")
	}
}

func TestRotateJWTKeyInvalidatesOldTokens(t *testing.T) {
	s := &Server{jwtKey: []byte("old-signing-key-old-signing-key-123")}
	oldToken, err := signJWT(s.signingKey())
	if err != nil {
		t.Fatalf("sign old: %v", err)
	}
	newKey, err := s.rotateJWTKey()
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if verifyJWT(oldToken, s.signingKey()) {
		t.Fatal("token signed with the old key must stop verifying")
	}
	newToken, err := signJWT(newKey)
	if err != nil {
		t.Fatalf("sign new: %v", err)
	}
	if !verifyJWT(newToken, s.signingKey()) {
		t.Fatal("fresh token must verify after rotation")
	}
}

func TestExtractTokenQueryParamOnlyOnSSE(t *testing.T) {
	plain := httptest.NewRequest("GET", "/api/tasks?token=leaked", nil)
	if got := extractToken(plain); got != "" {
		t.Fatalf("non-SSE query token accepted: %q", got)
	}
	stream := httptest.NewRequest("GET", "/api/exploration/activity/stream?token=ok", nil)
	if got := extractToken(stream); got != "ok" {
		t.Fatalf("SSE query token = %q, want ok", got)
	}
	events := httptest.NewRequest("GET", "/api/side-questions/1/events?token=ok2", nil)
	if got := extractToken(events); got != "ok2" {
		t.Fatalf("events query token = %q, want ok2", got)
	}
}

func TestCORSOriginAllowlist(t *testing.T) {
	if !allowedCORSOrigin("http://192.168.1.10:3000", "192.168.1.10:8787") {
		t.Fatal("same-host LAN dev origin should be allowed")
	}
	if !allowedCORSOrigin("http://localhost:3000", "example.com") {
		t.Fatal("loopback dev origin should be allowed")
	}
	if allowedCORSOrigin("https://attacker.example", "artex.example.com") {
		t.Fatal("third-party origin must be rejected")
	}
}

func TestResolveWithinRejectsSymlinkEscapes(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "missing"), filepath.Join(root, "dangling")); err != nil {
		t.Fatal(err)
	}
	if _, ok := resolveWithin(root, "link.txt"); ok {
		t.Fatal("symlink pointing outside root must be rejected")
	}
	if _, ok := resolveWithin(root, "dangling/new.txt"); ok {
		t.Fatal("path through dangling symlink must be rejected")
	}
	if abs, ok := resolveWithin(root, "../secret"); ok && !withinDir(root, abs) {
		t.Fatalf("lexical escape escaped root: %q", abs)
	}
	if _, ok := resolveWithin(root, "sub/new.txt"); !ok {
		t.Fatal("normal new file path should be allowed")
	}
}

func TestClientIPUsesXFFOnlyFromTrustedProxy(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/auth/login", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("X-Forwarded-For", "spoofed, 203.0.113.9")
	if got := clientIP(req); got != "203.0.113.9" {
		t.Fatalf("trusted proxy client IP = %q, want 203.0.113.9", got)
	}
	req.RemoteAddr = "198.51.100.7:5000"
	if got := clientIP(req); got != "198.51.100.7" {
		t.Fatalf("untrusted remote must ignore XFF, got %q", got)
	}
}

func TestMCPEnvMaskingAndMerge(t *testing.T) {
	masked := string(maskMCPEnv([]byte(`{"Authorization":"Bearer supersecret","X-Empty":""}`)))
	if strings.Contains(masked, "supersecret") {
		t.Fatalf("secret leaked in masked env: %s", masked)
	}
	if !strings.Contains(masked, notify.MaskedPrefix) {
		t.Fatalf("masked env missing prefix: %s", masked)
	}
	stored := []byte(`{"Authorization":"Bearer supersecret"}`)
	maskedBytes, err := json.Marshal(notify.MaskedValue("Bearer supersecret"))
	if err != nil {
		t.Fatal(err)
	}
	maskedVal := string(maskedBytes)
	unchanged, err := mergeMCPEnv(stored, []byte(`{"Authorization":`+maskedVal+`}`), false)
	if err != nil {
		t.Fatalf("merge unchanged: %v", err)
	}
	if !strings.Contains(string(unchanged), "supersecret") {
		t.Fatalf("masked value should preserve stored secret, got %s", unchanged)
	}
	if _, err := mergeMCPEnv(stored, []byte(`{"Authorization":`+maskedVal+`}`), true); err == nil {
		t.Fatal("endpoint change must reject carrying a masked credential")
	}
	cleared, err := mergeMCPEnv(stored, []byte(`{"Authorization":""}`), false)
	if err != nil || strings.Contains(string(cleared), "supersecret") {
		t.Fatalf("blank value should clear stored secret: %s err=%v", cleared, err)
	}
}

func TestSafeLLMTransportBlocksLinkLocal(t *testing.T) {
	if !blockedDialIP(net.ParseIP("169.254.169.254")) {
		t.Fatal("cloud metadata link-local IP must be blocked")
	}
	if blockedDialIP(net.ParseIP("127.0.0.1")) || blockedDialIP(net.ParseIP("10.0.0.5")) {
		t.Fatal("loopback/private model servers should remain allowed")
	}
	tr, err := safeLLMTransport("")
	if err != nil {
		t.Fatalf("safeLLMTransport: %v", err)
	}
	if _, err := tr.DialContext(context.Background(), "tcp", "169.254.169.254:80"); err == nil {
		t.Fatal("dial to link-local metadata IP must fail")
	}
}
