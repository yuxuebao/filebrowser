package fbhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPFromRequest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		headers map[string]string
		remote  string
		want    string
	}{
		{
			name:   "remote address without headers",
			remote: "203.0.113.7:51234",
			want:   "203.0.113.7",
		},
		{
			name:   "remote address without port",
			remote: "203.0.113.7",
			want:   "203.0.113.7",
		},
		{
			name:    "X-Real-Ip only",
			headers: map[string]string{"X-Real-Ip": "198.51.100.23"},
			remote:  "127.0.0.1:1234",
			want:    "198.51.100.23",
		},
		{
			name: "X-Forwarded-For skips private addresses",
			headers: map[string]string{
				"X-Forwarded-For": "10.0.0.5, 192.168.1.9, 198.51.100.77",
			},
			remote: "127.0.0.1:1234",
			want:   "198.51.100.77",
		},
		{
			name: "X-Forwarded-For all private falls back to X-Real-Ip",
			headers: map[string]string{
				"X-Forwarded-For": "10.0.0.5, 172.16.0.2",
				"X-Real-Ip":       "203.0.113.9",
			},
			remote: "127.0.0.1:1234",
			want:   "203.0.113.9",
		},
		{
			name: "X-Forwarded-For with invalid entries",
			headers: map[string]string{
				"X-Forwarded-For": "not-an-ip, 203.0.113.42",
			},
			remote: "127.0.0.1:1234",
			want:   "203.0.113.42",
		},
		{
			name:   "IPv6 remote address",
			remote: "[2001:db8::1]:8080",
			want:   "2001:db8::1",
		},
		{
			name: "public remote ignores spoofed headers",
			headers: map[string]string{
				"X-Forwarded-For": "203.0.113.99",
				"X-Real-Ip":       "203.0.113.99",
			},
			remote: "198.51.100.10:1234",
			want:   "198.51.100.10",
		},
		{
			name:    "invalid X-Real-Ip falls back to remote address",
			headers: map[string]string{"X-Real-Ip": "not-an-ip"},
			remote:  "127.0.0.1:1234",
			want:    "127.0.0.1",
		},
		{
			name: "X-Forwarded-For all private without X-Real-Ip falls back to remote",
			headers: map[string]string{
				"X-Forwarded-For": "10.0.0.5, 172.16.0.2",
			},
			remote: "127.0.0.1:1234",
			want:   "127.0.0.1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			if got := clientIPFromRequest(req); got != tc.want {
				t.Errorf("clientIPFromRequest() = %q; want %q", got, tc.want)
			}
		})
	}
}
