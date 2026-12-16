// Package operator creates handlers that protect the server providing the operator pages.
// The operator pages have no authentication, so the delivery server provides them only on a loopback address.
package operator

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// DefaultAddr is the default address on which the operator pages are provided.
const DefaultAddr = "127.0.0.1:8081"

// Protect passes to next only requests whose Host header names a loopback address or localhost and that were not sent from another origin.
func Protect(next http.Handler) http.Handler {
	// Prevent another website that the operator opened from sending a form to the operator pages and changing popups.
	return requireLoopbackHost(http.NewCrossOriginProtection().Handler(next))
}

// requireLoopbackHost passes to next only requests whose Host header names a loopback address or localhost.
// It prevents another website that the operator opened from reading the pages through DNS rebinding.
func requireLoopbackHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		addr, err := netip.ParseAddr(host)
		if !strings.EqualFold(host, "localhost") && (err != nil || !addr.IsLoopback()) {
			http.Error(w, "the host is not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
