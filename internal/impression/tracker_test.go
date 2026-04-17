package impression

import (
	"testing"
)

func TestBuildFingerprintHash(t *testing.T) {
	tests := []struct {
		name        string
		ip, ua, os, deviceModel string
		wantSameAs  bool // 相同输入是否产生相同输出
	}{
		{"相同输入产生相同哈希", "1.2.3.4", "Mozilla/5.0", "iOS", "iPhone14", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h1 := buildFingerprintHash(tc.ip, tc.ua, tc.os, tc.deviceModel)
			h2 := buildFingerprintHash(tc.ip, tc.ua, tc.os, tc.deviceModel)
			if h1 != h2 {
				t.Errorf("fingerprint not deterministic: %q != %q", h1, h2)
			}
			if len(h1) == 0 {
				t.Error("fingerprint hash should not be empty")
			}
		})
	}
}

func TestBuildFingerprintHashDiffers(t *testing.T) {
	h1 := buildFingerprintHash("1.2.3.4", "Mozilla/5.0", "iOS", "iPhone14")
	h2 := buildFingerprintHash("5.6.7.8", "Mozilla/5.0", "iOS", "iPhone14")
	if h1 == h2 {
		t.Error("different IPs should produce different hashes")
	}
}

func TestBuildFingerprintHashWithPort(t *testing.T) {
	// IP 带端口时应去掉端口
	withPort := buildFingerprintHash("1.2.3.4:12345", "ua", "iOS", "iPhone")
	withoutPort := buildFingerprintHash("1.2.3.4", "ua", "iOS", "iPhone")
	if withPort != withoutPort {
		t.Errorf("IP with port should produce same hash as without: %q vs %q", withPort, withoutPort)
	}
}
