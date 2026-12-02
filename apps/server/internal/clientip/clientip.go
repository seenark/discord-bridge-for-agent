// Package clientip resolves the caller's address behind Cloudflare Tunnel.
package clientip

import (
	"net"
	"net/http"
	"strings"
)

// From returns CF-Connecting-IP when present, else the socket address.
func From(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		return v
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
