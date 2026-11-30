package handlers

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// P2-4 回归：link-local（云元数据 169.254.169.254）等必须被视为禁止目标。
func TestIsDisallowedDestinationIP(t *testing.T) {
	cases := []struct {
		ip      string
		blocked bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true}, // AWS/GCP 云元数据
		{"169.254.0.1", true},
		{"fe80::1", true},
		{"fd00::1", true},
		{"0.0.0.0", true},
		{"::", true},
		{"224.0.0.1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"2606:4700:4700::1111", false},
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("bad test ip %s", c.ip)
		}
		if got := isDisallowedDestinationIP(ip); got != c.blocked {
			t.Fatalf("isDisallowedDestinationIP(%s)=%v want %v", c.ip, got, c.blocked)
		}
	}
	if !isDisallowedDestinationIP(nil) {
		t.Fatal("nil IP must be disallowed")
	}
}

func TestValidateDownloadURLRejectsInternalTargets(t *testing.T) {
	bad := []string{
		"http://127.0.0.1:8080/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]/x",
		"http://0.0.0.0/x",
		"http://localhost/x",
		"http://foo.localhost/x",
		"file:///etc/passwd",
		"ftp://example.com/x",
		"http:///no-host",
	}
	for _, raw := range bad {
		if err := validateDownloadURL(raw); err == nil {
			t.Fatalf("validateDownloadURL(%q) should fail", raw)
		}
	}
}

func TestValidateDownloadURLAcceptsPublicLiteral(t *testing.T) {
	// IP 字面量不触发 DNS 查询，适合做无网络单测
	if err := validateDownloadURL("https://1.1.1.1/download/app.zip"); err != nil {
		t.Fatalf("public IP literal should pass: %v", err)
	}
}

// safe client 必须在 Dial 阶段拒绝回环地址（即使 URL 本身通过了解析）。
func TestSSRFSafeClientBlocksLoopbackDial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := newSSRFSafeHTTPClient(2 * time.Second)
	resp, err := client.Get(srv.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatalf("safe client must refuse to dial loopback (%s)", srv.URL)
	}
}

// safe client 不跟随重定向（避免 302 → 内网）：客户端层面固定返回 ErrUseLastResponse。
func TestSSRFSafeClientDoesNotFollowRedirect(t *testing.T) {
	client := newSSRFSafeHTTPClient(2 * time.Second)
	if client.CheckRedirect == nil {
		t.Fatal("safe client must set CheckRedirect")
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	if err := client.CheckRedirect(req, nil); err != http.ErrUseLastResponse {
		t.Fatalf("CheckRedirect=%v want ErrUseLastResponse", err)
	}
}
