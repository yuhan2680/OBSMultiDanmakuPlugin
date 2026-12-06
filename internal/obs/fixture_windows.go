//go:build windows && obscheck

package obs

import (
	"context"
	"errors"
)

// FixtureRequest provides the OBS operations used only by the opt-in portable
// studio test. Production builds do not contain this method.
func (c *Client) FixtureRequest(ctx context.Context, request string, data, out any) error {
	switch request {
	case "GetVersion", "GetProfileList", "GetInputList", "GetCurrentProgramScene", "GetSourceScreenshot", "StartStream", "StopStream":
		return c.request(ctx, request, data, out)
	}
	return errors.New("unknown fixture request")
}
