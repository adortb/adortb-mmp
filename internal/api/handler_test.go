package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientIP(t *testing.T) {
	tests := []struct {
		name    string
		xff     string
		remote  string
		wantIP  string
	}{
		{
			name:   "X-Forwarded-For 单个 IP",
			xff:    "1.2.3.4",
			wantIP: "1.2.3.4",
		},
		{
			name:   "X-Forwarded-For 多个 IP，取第一个",
			xff:    "1.2.3.4, 5.6.7.8, 9.0.1.2",
			wantIP: "1.2.3.4",
		},
		{
			name:   "无 X-Forwarded-For，使用 RemoteAddr",
			remote: "10.0.0.1:8080",
			wantIP: "10.0.0.1:8080",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.remote != "" {
				r.RemoteAddr = tc.remote
			}
			got := clientIP(r)
			if got != tc.wantIP {
				t.Errorf("clientIP() = %q, want %q", got, tc.wantIP)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	writeJSON(w, http.StatusOK, map[string]string{"key": "value"})

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if !strings.Contains(w.Body.String(), `"key"`) {
		t.Errorf("body missing expected content: %s", w.Body.String())
	}
}
