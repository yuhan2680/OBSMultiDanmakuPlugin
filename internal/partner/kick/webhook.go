package kick

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/kickchat"
)

type user struct {
	ID        int64  `json:"user_id"`
	Slug      string `json:"channel_slug"`
	Name      string `json:"username"`
	Anonymous bool   `json:"is_anonymous"`
	Identity  struct {
		Badges []kickchat.Badge `json:"badges"`
	} `json:"identity"`
}

type event struct {
	RepliesTo struct {
		MessageID string `json:"message_id"`
	} `json:"replies_to"`
	ID, Status string
	RedeemedAt string `json:"redeemed_at"`
	Reward     struct {
		Title string
		Cost  *int64
	}
	Redeemer                                          user
	Broadcaster, Sender, Follower, Subscriber, Gifter user
	Giftees                                           []user
	Content                                           string `json:"content"`
	MessageID                                         string `json:"message_id"`
	Created                                           string `json:"created_at"`
	Duration                                          int    `json:"duration"`
	Gift                                              struct {
		Amount        int64
		Name, Message string
	}
}

func (d event) normalize(room, kind, id string, at time.Time) (chat.Event, bool) {
	e := chat.Event{Platform: "kick", RoomID: room, EventID: "kick/" + id, PublishedAt: at}
	who := d.Sender
	if ts, err := time.Parse(time.RFC3339Nano, d.Created); err == nil {
		e.PublishedAt = ts
	}
	switch kind {
	case "chat.message.sent":
		if d.Content == "" || d.MessageID == "" {
			return chat.Event{}, false
		}
		e.Kind, e.EventID, e.Text = "text", d.MessageID, d.Content
		kickchat.MarkReply(&e, d.RepliesTo.MessageID)
	case rewardEvent:
		// Never forward user_input or the description to any desktop. A
		// pending request may be rejected or contain a private appeal.
		title := strings.TrimSpace(d.Reward.Title)
		stamp, err := time.Parse(time.RFC3339Nano, d.RedeemedAt)
		if d.Status != "accepted" || len(d.ID) > 128 || strings.TrimSpace(d.ID) == "" || title == "" || err != nil ||
			d.Reward.Cost == nil || *d.Reward.Cost < 0 {
			return chat.Event{}, false
		}
		who = d.Redeemer
		e.Kind, e.Text, e.PublishedAt = "reward", title, stamp
		e.SourceUnits = fmt.Sprintf("%d 频道积分", *d.Reward.Cost)
		e.EventID = kickchat.RewardID(d.ID)
	case "channel.followed":
		who = d.Follower
		e.Kind, e.Text = "follow", "关注了主播"
	case "channel.subscription.new", "channel.subscription.renewal":
		who = d.Subscriber
		e.Kind, e.Text = "subscription", "订阅了频道"
		if kind == "channel.subscription.renewal" {
			e.Text = "续订了频道"
		}
		if d.Duration > 0 {
			e.SourceUnits = fmt.Sprintf("%d 个月", d.Duration)
		}
	case "channel.subscription.gifts":
		who = d.Gifter
		if len(d.Giftees) == 0 {
			return chat.Event{}, false
		}
		e.Kind, e.Text, e.SourceUnits = "gift", "赠送订阅", fmt.Sprintf("× %d", len(d.Giftees))
	case "kicks.gifted":
		if d.Gift.Amount <= 0 {
			return chat.Event{}, false
		}
		e.Kind, e.Text = "gift", strings.TrimSpace(d.Gift.Name+" "+d.Gift.Message)
		e.Amount = &chat.Money{Decimal: strconv.FormatInt(d.Gift.Amount, 10), Currency: "KICKs"}
	default:
		return chat.Event{}, false
	}
	if !who.Anonymous {
		if who.ID <= 0 {
			return chat.Event{}, false
		}
		e.AuthorID = strconv.FormatInt(who.ID, 10)
		e.AuthorName = who.Name
		kickchat.Decorate(&e, who.Identity.Badges)
	}
	return e, true
}

func (s *Server) verify(ctx context.Context, body, signature []byte, id, stamp string) bool {
	h := sha256.New()
	h.Write([]byte(id + "." + stamp + "."))
	h.Write(body)
	digest := h.Sum(nil)
	for _, rotate := range []bool{false, true} {
		key, err := s.publicKey(ctx, rotate)
		if err != nil {
			return false
		}
		if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest, signature) == nil {
			return true
		}
	}
	return false
}

func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	const prefix = "Kick-Event-"
	for _, name := range []string{"Message-Id", "Subscription-Id", "Signature", "Message-Timestamp", "Type", "Version"} {
		values := r.Header.Values(prefix + name)
		if len(values) != 1 || values[0] == "" || len(values[0]) > 1024 {
			w.WriteHeader(400)
			return
		}
	}
	id, stamp := r.Header.Get(prefix+"Message-Id"), r.Header.Get(prefix+"Message-Timestamp")
	kind, subscription := r.Header.Get(prefix+"Type"), r.Header.Get(prefix+"Subscription-Id")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	now := time.Now()
	if err != nil || at.Before(now.Add(-5*time.Minute)) || at.After(now.Add(5*time.Minute)) || len(id) > 128 || r.Header.Get(prefix+"Version") != "1" {
		w.WriteHeader(400)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	signature, err := base64.StdEncoding.DecodeString(r.Header.Get(prefix + "Signature"))
	if err != nil || !s.verify(r.Context(), body, signature, id, stamp) {
		w.WriteHeader(401)
		return
	}
	var d event
	if json.Unmarshal(body, &d) != nil {
		w.WriteHeader(400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// A single Kick application can have other subscriptions. Acknowledge
	// valid but unrelated deliveries without reading them into the local feed.
	if s.active[subscription] != kind || d.Broadcaster.ID != s.user || !strings.EqualFold(s.cfg.Room, d.Broadcaster.Slug) {
		w.WriteHeader(204)
		return
	}
	if e, ok := d.normalize(s.cfg.Room, kind, id, at); ok {
		s.feed.Publish(e)
	}
	w.WriteHeader(204)
}
