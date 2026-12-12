package netutil

import "testing"

func TestPublicOnly(t *testing.T) {
	blocked := []string{
		"127.0.0.1:80",
		"10.0.0.1:443",
		"172.16.0.5:8080",
		"192.168.1.1:80",
		"169.254.169.254:80",
		"100.64.0.1:80",
		"0.0.0.0:80",
		"224.0.0.1:80",
		"[::1]:443",
		"[fe80::1]:443",
		"[fc00::1]:443",
		"[::ffff:127.0.0.1]:80",
		"[::ffff:169.254.169.254]:80",
		"not-an-ip:80",
	}
	for _, addr := range blocked {
		if err := PublicOnly("tcp", addr, nil); err == nil {
			t.Errorf("PublicOnly(%q) = nil, want error", addr)
		}
	}

	allowed := []string{
		"8.8.8.8:443",
		"1.1.1.1:80",
		"[2001:4860:4860::8888]:443",
	}
	for _, addr := range allowed {
		if err := PublicOnly("tcp", addr, nil); err != nil {
			t.Errorf("PublicOnly(%q) = %v, want nil", addr, err)
		}
	}
}
