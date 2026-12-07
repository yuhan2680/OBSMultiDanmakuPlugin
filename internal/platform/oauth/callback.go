package oauth

import (
	"crypto/subtle"
	"net/url"
	"sync"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// CallbackReceiver accepts only the state issued for this browser attempt.
// Consume it at HTTP receipt, before a token exchange can block or be replayed.
type CallbackReceiver struct {
	mu      sync.Mutex
	state   string
	replies chan chat.Callback
}

func NewCallbackReceiver() *CallbackReceiver {
	return &CallbackReceiver{replies: make(chan chat.Callback, 1)}
}

func (r *CallbackReceiver) Browser(open func(string) error) func(string) error {
	return func(link string) error {
		u, err := url.Parse(link)
		if err != nil {
			return err
		}
		r.mu.Lock()
		r.state = u.Query().Get("state")
		r.mu.Unlock()
		return open(link)
	}
}

func (r *CallbackReceiver) Accept(cb chat.Callback) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state == "" || subtle.ConstantTimeCompare([]byte(cb.State), []byte(r.state)) != 1 {
		return false
	}
	r.state = ""
	r.replies <- cb
	return true
}

func (r *CallbackReceiver) Replies() <-chan chat.Callback { return r.replies }
