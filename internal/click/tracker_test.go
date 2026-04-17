package click

import (
	"testing"
)

func TestBuildFingerprintHash(t *testing.T) {
	tests := []struct {
		name        string
		ip          string
		ua          string
		os          string
		deviceModel string
	}{
		{"完整字段", "1.2.3.4", "Mozilla/5.0 iPhone", "iOS", "iPhone14"},
		{"带端口的 IP", "1.2.3.4:12345", "Mozilla/5.0", "Android", "Pixel7"},
		{"空 UA", "10.0.0.1", "", "iOS", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := BuildFingerprintHash(tc.ip, tc.ua, tc.os, tc.deviceModel)
			if len(h) != 32 {
				t.Errorf("hash length = %d, want 32 (128-bit hex)", len(h))
			}
			// 幂等性：相同输入应产生相同哈希
			h2 := BuildFingerprintHash(tc.ip, tc.ua, tc.os, tc.deviceModel)
			if h != h2 {
				t.Errorf("hash not idempotent: %q != %q", h, h2)
			}
		})
	}
}

func TestBuildFingerprintHashDifferentInputs(t *testing.T) {
	h1 := BuildFingerprintHash("1.2.3.4", "Safari", "iOS", "iPhone14")
	h2 := BuildFingerprintHash("1.2.3.5", "Safari", "iOS", "iPhone14")
	h3 := BuildFingerprintHash("1.2.3.4", "Chrome", "Android", "Pixel7")

	if h1 == h2 {
		t.Error("different IPs should produce different hashes")
	}
	if h1 == h3 {
		t.Error("different UA/OS should produce different hashes")
	}
}

func TestNormalizeIP(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"1.2.3.4:8080", "1.2.3.4"},
		{"1.2.3.4", "1.2.3.4"},
		{"::1", "::1"},
		{"[::1]:9090", "::1"},
	}

	for _, tc := range tests {
		got := normalizeIP(tc.input)
		if got != tc.want {
			t.Errorf("normalizeIP(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
