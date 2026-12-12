package publicnet

import (
	"errors"
	"net/netip"
	"testing"
)

func TestRejectSpecialDestinations(t *testing.T) {
	for _, address := range []string{"0.0.0.0", "127.0.0.1", "10.1.2.3", "169.254.169.254", "100.64.0.1", "192.0.2.1", "198.18.2.1", "224.0.0.1", "240.0.0.2", "::", "::1", "::ffff:192.168.1.1", "64:ff9b::a00:1", "fc00::1", "fe80::1", "2001:db8::1", "2002:7f00:1::1", "3fff::1", "5f00::1"} {
		if IsPublic(netip.MustParseAddr(address)) {
			t.Errorf("%s accepted", address)
		}
	}
	for _, dest := range []string{"127.0.0.1:443", "[::1]:443", "[::ffff:127.0.0.1]:443", "invalid"} {
		conn, err := DialContext(t.Context(), "tcp", dest)
		if conn != nil || !errors.Is(err, ErrAddress) {
			t.Errorf("%s: %v", dest, err)
		}
	}
	for _, address := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		if !IsPublic(netip.MustParseAddr(address)) {
			t.Errorf("%s blocked", address)
		}
	}
}
