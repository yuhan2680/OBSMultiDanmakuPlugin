package oauth

import (
	"crypto/subtle"
	"net/url"
	"sync"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// ParseCallback accepts one state and one provider result, including an
// explicit denial. Ambiguous input must not consume the current attempt.
func ParseCallback(raw string) (chat.Callback, bool) {
	q, err := url.ParseQuery(raw)
	if err != nil || len(q["state"]) != 1 || len(q["code"])+len(q["error"]) != 1 {
		return chat.Callback{}, false
	}
	state, code, denial := q.Get("state"), q.Get("code"), q.Get("error")
	if len(state) == 0 || len(state) > 1024 || len(code) > 4096 || len(denial) > 4096 || code == "" && denial == "" {
		return chat.Callback{}, false
	}
	return chat.Callback{State: state, Code: code}, true
}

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
