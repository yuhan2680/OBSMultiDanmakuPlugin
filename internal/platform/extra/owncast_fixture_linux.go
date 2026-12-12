//go:build owncastfixture

package extra

import (
	"context"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"net/http"
	"time"
)

// OwncastFixture is linked only in the isolated Linux test binary. The
// supplied transport maps this one test site to the disposable local server.
func OwncastFixture(ctx context.Context, tr http.RoundTripper, emit Emit, report Report) error {
	return owncastWeb(ctx, chat.Config{Room: "stream.example.org", Mode: "web", DirectReadApproved: true}, emit, report, tr, 2*time.Second)
}
