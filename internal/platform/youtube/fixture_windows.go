//go:build windows && obscheck

package youtube

import (
	"crypto/tls"
	"crypto/x509"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// RouteStreamFixture is used by serial obscheck tests, before starting any
// chat sessions. The test CA stays in memory and is never installed.
func RouteStreamFixture(port uint16, roots *x509.CertPool) func() {
	original := openStreamChannel
	openStreamChannel = func() (*grpc.ClientConn, error) {
		return grpc.NewClient("passthrough:///127.0.0.1:"+strconv.Itoa(int(port)),
			grpc.WithNoProxy(),
			grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12})),
			grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(4<<20)))
	}
	return func() { openStreamChannel = original }
}
