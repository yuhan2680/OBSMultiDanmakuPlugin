// Package publicnet restricts operator-supplied network destinations to
// public hosts. The dialer pins the addresses it checks for each connection.
package publicnet

import (
	"context"
	"errors"
	"net"
	"net/netip"
)

var ErrAddress = errors.New("目标必须解析到公网地址")

func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, network := range nonPublic {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

// IsGlobalUnicast also includes shared, reserved, documentation and transition
// ranges. Restrict operator-supplied destinations to native public addresses.
var nonPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "::/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16", "3fff::/20", "5f00::/16", "2001:2::/48", "2001:10::/28", "2001:20::/28", "2001:30::/28", "100:0:0:1::/64"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

func DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrAddress
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	machine := make(map[netip.Addr]bool)
	for _, a := range local {
		if prefix, err := netip.ParsePrefix(a.String()); err == nil {
			machine[prefix.Addr().Unmap()] = true
		}
	}
	// Pin each dial to a checked answer; do not ask a second resolver to dial the hostname.
	for _, ip := range ips {
		if !IsPublic(ip) || machine[ip.Unmap()] {
			return nil, ErrAddress
		}
	}
	var dialer net.Dialer
	last := ErrAddress
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}
