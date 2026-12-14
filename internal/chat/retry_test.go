package chat

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestResponseWait(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		code  int
		hint  string
		cause error
		after time.Duration
	}{
		{429, " 99 ", ErrLimited, 99 * time.Second},
		{503, now.UTC().Add(2 * time.Minute).Format(http.TimeFormat), ErrServiceBusy, 2 * time.Minute},
		{429, now.UTC().Add(-time.Hour).Format(http.TimeFormat), ErrLimited, 0},
		{503, "0", ErrServiceBusy, 0},
	} {
		err := ResponseWait(tc.code, tc.hint)
		detail, delay := RetryInfo(fmt.Errorf("private URL: %w", err))
		if !errors.Is(err, tc.cause) || detail == "" || strings.Contains(detail, "private") || delay < 0 || delay > tc.after || delay < tc.after-5*time.Second {
			t.Fatal(tc, err, delay, detail)
		}
	}
	for _, raw := range []string{"", "+4", "-7", "NaN", "1, 2", "1.5", "99999999999999999999999", "secret"} {
		if err := ResponseWait(429, raw); err != nil {
			t.Fatal(raw, err)
		}
	}
	for _, code := range []int{200, 302, 400, 401, 403, 404, 500} {
		if err := ResponseWait(code, "60"); err != nil {
			t.Fatal(code, err)
		}
	}
}
