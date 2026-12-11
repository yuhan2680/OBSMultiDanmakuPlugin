//go:build windows && obscheck

package app

import "crypto/x509"

// RouteFixture must be called on the new, idle test app before any pairing.
func (a *App) RouteFixture(ports map[string]uint16, roots *x509.CertPool) {
	a.engine.RouteFixture(ports, roots)
}
