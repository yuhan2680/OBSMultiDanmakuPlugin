package chat

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// A provider wait contains only a deadline and a fixed, local description.
// In particular, never retain response bodies, signed URLs or raw headers.
type providerWait struct {
	cause error
	until time.Time
}

var (
	ErrDataTransfer  = errors.New("暂时无法读取平台数据，请检查网络，稍后自动重试")
	ErrChatHandshake = errors.New("暂时无法连接聊天室，稍后自动重试")
	ErrServiceBusy   = errors.New("平台服务暂时不可用，稍后自动重试")
)

func (w *providerWait) Unwrap() error { return w.cause }
func (w *providerWait) Error() string {
	if w.cause == ErrLimited {
		return "平台限流，将按平台要求等待后重试"
	}
	return w.cause.Error()
}

// ResponseWait returns nil when there is no usable Retry-After instruction.
// This preserves each adapter's handling of refusals without an explicit
// retry time. Both delay-seconds and HTTP-date are defined by RFC 9110 §10.2.3.
func ResponseWait(status int, hint string) error {
	var cause error
	switch status {
	case http.StatusTooManyRequests:
		cause = ErrLimited
	case http.StatusServiceUnavailable:
		cause = ErrServiceBusy
	default:
		return nil
	}
	hint = strings.TrimSpace(hint)
	if n, err := strconv.ParseUint(hint, 10, 32); err == nil {
		return &providerWait{cause, time.Now().Add(time.Duration(n) * time.Second)}
	}
	if at, err := http.ParseTime(hint); err == nil {
		return &providerWait{cause, at}
	}
	return nil
}

// RetryInfo keeps the provider deadline independent of the normal cap on
// reconnect backoff. Resolve the wait only after the old session is closed.
func RetryInfo(err error) (string, time.Duration) {
	var wait *providerWait
	if errors.As(err, &wait) {
		return wait.Error(), max(0, time.Until(wait.until))
	}
	for _, known := range []error{ErrRoomPage, ErrDataTransfer, ErrChatHandshake, ErrServiceBusy} {
		if errors.Is(err, known) {
			return known.Error(), 0
		}
	}
	return "", 0
}
