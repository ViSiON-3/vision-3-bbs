package webterm

import (
	"net/http"
	"strings"
	"testing"
)

func TestClientAddr(t *testing.T) {
	const proxy = "10.0.0.2:5000"
	proxies := []string{"10.0.0.0/24", "127.0.0.1", "::1"}
	tests := []struct {
		name    string
		proxies []string
		peer    string
		host    string
		header  http.Header
		want    string // the caller's IP
		wantErr string
	}{
		{name: "direct", peer: "203.0.113.5:4000", want: "203.0.113.5"},
		{name: "direct IPv6", peer: "[2001:db8::5]:4000", want: "2001:db8::5"},
		{name: "IPv4 mapped into IPv6 is the IPv4 address", peer: "[::ffff:203.0.113.5]:4000", want: "203.0.113.5"},
		{name: "on the board's machine", peer: "127.0.0.1:4000", host: "localhost:8023", want: "127.0.0.1"},
		{name: "listed proxy", proxies: proxies, peer: proxy, header: xff("198.51.100.7"), want: "198.51.100.7"},
		{name: "listed proxy, IPv6 caller", proxies: proxies, peer: "[::1]:5000", header: xff("2001:db8::7"), want: "2001:db8::7"},
		{name: "listed proxy that adds the port", proxies: proxies, peer: proxy, header: xff("198.51.100.7:1234"), want: "198.51.100.7"},
		{name: "two listed proxies", proxies: proxies, peer: proxy, header: xff("198.51.100.7, 10.0.0.3"), want: "198.51.100.7"},
		{name: "a caller forging the left hand entries", proxies: proxies, peer: proxy, header: xff("127.0.0.1, 192.0.2.1, 198.51.100.7"), want: "198.51.100.7"},
		{name: "a caller forging a header line of its own", proxies: proxies, peer: proxy, header: xff("192.0.2.1", "198.51.100.7"), want: "198.51.100.7"},
		{name: "a caller posing as a listed proxy's client", proxies: proxies, peer: "203.0.113.5:4000", header: xff("198.51.100.7"), wantErr: "trustedProxies"},
		{name: "unlisted proxy", peer: proxy, header: xff("198.51.100.7"), wantErr: "trustedProxies"},
		{name: "unlisted proxy, Forwarded", peer: proxy, header: http.Header{"Forwarded": {"for=198.51.100.7"}}, wantErr: "trustedProxies"},
		{name: "unlisted proxy on this machine that says nothing", peer: "127.0.0.1:5000", host: "bbs.example.com", wantErr: "trustedProxies"},
		{name: "listed proxy without the header", proxies: proxies, peer: proxy, wantErr: "no usable"},
		{name: "listed proxy with a bad header", proxies: proxies, peer: proxy, header: xff("unknown"), wantErr: "no usable"},
		{name: "listed proxy forwarding a loopback address", proxies: []string{"10.0.0.2"}, peer: proxy, header: xff("127.0.0.1"), wantErr: "forwarded the address"},
		{name: "nothing but proxies", proxies: proxies, peer: proxy, header: xff("10.0.0.9"), wantErr: "only trusted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := parseProxies(tt.proxies)
			if err != nil {
				t.Fatal(err)
			}
			r := &http.Request{RemoteAddr: tt.peer, Host: tt.host, Header: tt.header}
			got, err := clientAddr(r, list)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("clientAddr = %v, %v; want an error with %q", got, err, tt.wantErr)
				}
				return
			}
			if err != nil || got.IP.String() != tt.want {
				t.Fatalf("clientAddr = %v, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func xff(v ...string) http.Header { return http.Header{"X-Forwarded-For": v} }

func TestBadProxyEntryIsAnError(t *testing.T) {
	_, err := NewServer(Config{Port: 1, TrustedProxies: []string{"10.0.0.1", "nginx"},
		Admit: admitAll, Release: releaseNone, SessionHandler: func(*Session) {}})
	if err == nil || !strings.Contains(err.Error(), `"nginx"`) {
		t.Fatalf("NewServer = %v, want an error naming the bad entry", err)
	}
}
