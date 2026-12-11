//go:build windows && obscheck

package media

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"maps"
	"net"
	"strconv"
)

// RouteFixture is compiled only for the isolated OBS integration test.
// It replaces the entire dialer before the engine starts. An unknown
// destination fails closed and never reaches DNS or the public network.
func (e *Engine) RouteFixture(ports map[string]uint16, roots *x509.CertPool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != nil || roots == nil {
		panic("invalid fixture lifecycle")
	}
	routes := maps.Clone(ports)
	e.tlsConfig = &tls.Config{RootCAs: roots.Clone(), MinVersion: tls.VersionTLS12}
	e.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil || network != "tcp" || routes[host] == 0 {
			return nil, errEndpoint
		}
		var d net.Dialer
		return d.DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(routes[host]))))
	}
}
