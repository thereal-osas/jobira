package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// ClientIPResolver returns a function that finds the client's IP. It only
// reads X-Forwarded-For when the request comes from a trusted proxy, so a
// client can't pick its own rate-limit key by sending the header directly.
// trusted holds IPs or CIDRs, e.g. "10.0.0.0/8". With none, the remote
// address is always used.
func ClientIPResolver(trusted []string) (func(*http.Request) string, error) {
	networks := make([]*net.IPNet, 0, len(trusted))

	for _, entry := range trusted {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		if !strings.Contains(entry, "/") {
			ip := net.ParseIP(entry)
			if ip == nil {
				return nil, fmt.Errorf("invalid trusted proxy %q", entry)
			}

			bits := 32
			if ip.To4() == nil {
				bits = 128
			}

			entry = fmt.Sprintf("%s/%d", ip.String(), bits)
		}

		_, network, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy %q", entry)
		}

		networks = append(networks, network)
	}

	isTrusted := func(ip net.IP) bool {
		for _, network := range networks {
			if network.Contains(ip) {
				return true
			}
		}

		return false
	}

	return func(r *http.Request) string {
		remote := remoteIP(r)

		remoteParsed := net.ParseIP(remote)
		if remoteParsed == nil || !isTrusted(remoteParsed) {
			return remote
		}

		// Walk the chain from the nearest hop. The first address that is
		// not one of our proxies is the client.
		hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(hops) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(hops[i]))
			if ip == nil {
				break
			}

			if !isTrusted(ip) {
				return ip.String()
			}
		}

		return remote
	}, nil
}
