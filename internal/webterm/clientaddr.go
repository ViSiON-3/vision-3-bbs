package webterm

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// forwardingHeaders are the headers by which a reverse proxy gives itself away.
var forwardingHeaders = []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip"}

// parseProxies reads the sysop's trusted proxies, each an IP address or a CIDR
// range. A bad entry is an error: skipping it would refuse every caller behind
// that proxy with nothing to say why.
func parseProxies(entries []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, e := range entries {
		e = strings.TrimSpace(e)
		if p, err := netip.ParsePrefix(e); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(e)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q is not an IP address or CIDR range", e)
		}
		a = a.Unmap().WithZone("")
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func trusted(proxies []netip.Prefix, a netip.Addr) bool {
	for _, p := range proxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// clientAddr returns the address of the caller behind r, which bans, limits
// and the ACS go by.
//
// It fails rather than settle for the address of a proxy. Every caller would
// share that address, and a proxy on the board's own machine has a loopback
// one, which the ACS takes for somebody at the console.
func clientAddr(r *http.Request, proxies []netip.Prefix) (*net.TCPAddr, error) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return nil, fmt.Errorf("unreadable peer address %q", r.RemoteAddr)
	}
	peerIP := peer.Addr().Unmap().WithZone("")

	if !trusted(proxies, peerIP) {
		for _, h := range forwardingHeaders {
			if len(r.Header.Values(h)) > 0 {
				return nil, fmt.Errorf("%s sent a %s header but is not in webTerminal.trustedProxies", peerIP, h)
			}
		}
		// A proxy that adds no header still asks for the public host name.
		if peerIP.IsLoopback() && !isLoopbackHost(r.Host) {
			return nil, fmt.Errorf("%s asked for host %q: a proxy on this machine must be in webTerminal.trustedProxies and send X-Forwarded-For", peerIP, r.Host)
		}
		return tcpAddr(peerIP, peer.Port()), nil
	}

	// Each proxy appends the address it was called from, so only the right
	// hand end is the proxies' own word. What is left of the first address
	// that is not a listed proxy came from the caller and may be forged.
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := parseHop(strings.TrimSpace(hops[i]))
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %s sent no usable X-Forwarded-For: %w", peerIP, err)
		}
		if trusted(proxies, hop) {
			continue
		}
		if hop.IsLoopback() || hop.IsUnspecified() {
			return nil, fmt.Errorf("trusted proxy %s forwarded the address %s", peerIP, hop)
		}
		return tcpAddr(hop, 0), nil
	}
	return nil, fmt.Errorf("trusted proxy %s forwarded only trusted proxies' addresses", peerIP)
}

// parseHop reads one X-Forwarded-For entry. Some proxies include the port.
func parseHop(s string) (netip.Addr, error) {
	if s == "" {
		return netip.Addr{}, errors.New("empty entry")
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap().WithZone(""), nil
	}
	a, err := netip.ParseAddr(strings.Trim(s, "[]"))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("bad entry %q", s)
	}
	return a.Unmap().WithZone(""), nil
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && a.Unmap().IsLoopback()
}

func tcpAddr(a netip.Addr, port uint16) *net.TCPAddr {
	return net.TCPAddrFromAddrPort(netip.AddrPortFrom(a, port))
}
