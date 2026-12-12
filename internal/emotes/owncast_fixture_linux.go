//go:build owncastfixture

package emotes

import (
	"context"
	"errors"
	"net/http"
)

// OwncastFixture runs in a network namespace containing only the packaged
// test server. The supplied transport maps its fixed test domain to loopback.
func OwncastFixture(ctx context.Context, tr http.RoundTripper) error {
	c := New()
	defer c.Close()
	c.siteClient.Transport = tr
	result, err := c.SyncChannel(ctx, "owncast", "owncast", "stream.example.org", nil)
	if err != nil {
		return err
	}
	for _, item := range result.Items {
		if item.Name == ":mdfixture:" {
			img, ok := c.Image("owncast-channel-owncast", item.ID)
			if ok && img.MIME == "image/png" {
				return nil
			}
		}
	}
	return errors.New("Owncast test emoji unavailable")
}
