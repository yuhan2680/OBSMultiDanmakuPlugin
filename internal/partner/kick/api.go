// Package kick subscribes an operator's registered Kick application to the
// official read-only events of one channel. It never needs a user's password.
package kick

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const (
	base          = "https://api.kick.com/public/v1/"
	tokenEndpoint = "https://id.kick.com/oauth/token"
	subscriptions = "events/subscriptions"
)

var types = []string{"chat.message.sent", "channel.followed", "channel.subscription.new", "channel.subscription.renewal", "channel.subscription.gifts", "kicks.gifted"}

const rewardEvent = "channel.reward.redemption.updated"

type Config struct {
	Room, PairKey, ClientID, Secret string
	Rewards                         bool // The provider may include private redemption notes in this callback.
}

type Server struct {
	cfg  Config
	http *http.Client
	feed partner.Feed
	// Feed serializes lifecycle calls. Only these calls use token and owned.
	token   string
	expires time.Time
	owned   []string
	partial bool

	mu     sync.Mutex
	user   int64
	active map[string]string // subscription id -> event type

	keys      sync.Mutex
	public    *rsa.PublicKey
	fetched   time.Time
	attempted time.Time
}

func NewServer(c Config, rt http.RoundTripper) (*Server, error) {
	if _, err := rooms.Extra("kick", c.Room); err != nil || !partner.ValidKey(c.PairKey) || c.ClientID == "" || c.Secret == "" {
		return nil, partner.ErrRejected
	}
	s := &Server{cfg: c, http: partner.HTTP(rt, 6*time.Second)}
	s.feed = partner.Feed{Platform: "kick", Room: c.Room, PairKey: c.PairKey, Start: s.subscribe, Stop: s.unsubscribe, Partial: func() bool { return s.partial }}
	return s, nil
}
func (s *Server) Register(m *http.ServeMux) {
	s.feed.Register(m)
	m.HandleFunc("POST /kick/events", s.webhook)
}
func (s *Server) Cleanup(shutdown bool) error { return s.feed.Cleanup(shutdown) }

func (s *Server) invoke(req *http.Request, v any) error {
	req.Header.Set("Accept", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		return partner.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 400 || res.StatusCode == 422 || res.StatusCode == 429 {
		return partner.ErrRejected
	}
	if res.StatusCode == 204 && v == nil {
		return nil
	}
	if res.StatusCode != 200 {
		return partner.ErrUnavailable
	}
	if v == nil {
		return nil
	}
	return partner.Decode(res.Body, v)
}

func (s *Server) authorize(ctx context.Context) error {
	if s.token != "" && time.Until(s.expires) > time.Minute {
		return nil
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {s.cfg.ClientID}, "client_secret": {s.cfg.Secret}}
	req, _ := http.NewRequestWithContext(ctx, "POST", tokenEndpoint, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var v struct {
		Access   string      `json:"access_token"`
		Type     string      `json:"token_type"`
		Lifetime json.Number `json:"expires_in"`
	}
	if err := s.invoke(req, &v); err != nil {
		return err
	}
	ttl, err := v.Lifetime.Int64()
	if err != nil || ttl <= 0 || v.Access == "" || !strings.EqualFold(v.Type, "bearer") {
		return partner.ErrRejected
	}
	s.token, s.expires = v.Access, time.Now().Add(time.Duration(min(ttl, 86400))*time.Second)
	return nil
}

func (s *Server) call(ctx context.Context, method, path string, body, reply any) error {
	if err := s.authorize(ctx); err != nil {
		return err
	}
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, _ := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+s.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err := s.invoke(req, reply); err != nil {
		s.token = ""
		return err
	}
	return nil
}

func (s *Server) publicKey(ctx context.Context, rotate bool) (*rsa.PublicKey, error) {
	s.keys.Lock()
	defer s.keys.Unlock()
	if !rotate && s.public != nil && time.Since(s.fetched) < time.Hour {
		return s.public, nil
	}
	if time.Since(s.attempted) < time.Minute {
		if s.public == nil {
			return nil, partner.ErrUnavailable
		}
		return s.public, nil
	}
	s.attempted = time.Now()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"public-key", nil)
	var reply struct {
		Data struct {
			Key string `json:"public_key"`
		}
	}
	if err := s.invoke(req, &reply); err != nil {
		return nil, err
	}
	block, _ := pem.Decode([]byte(reply.Data.Key))
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, partner.ErrRejected
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	k, ok := key.(*rsa.PublicKey)
	if err != nil || !ok || k.N.BitLen() < 2048 {
		return nil, partner.ErrRejected
	}
	s.fetched, s.public = time.Now(), k
	return k, nil
}

type sub struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
}

func (s *Server) subscribe(ctx context.Context) error {
	if _, err := s.publicKey(ctx, false); err != nil {
		return err
	}
	var channels struct {
		Data []struct {
			Slug   string
			UserID int64 `json:"broadcaster_user_id"`
		}
	}
	if err := s.call(ctx, "GET", "channels?slug="+url.QueryEscape(s.cfg.Room), nil, &channels); err != nil {
		return err
	}
	if len(channels.Data) != 1 || channels.Data[0].UserID < 1 || !strings.EqualFold(channels.Data[0].Slug, s.cfg.Room) {
		return partner.ErrRejected
	}
	uid := channels.Data[0].UserID
	var old struct {
		Data []struct {
			ID, Event, Method string
			UserID            int64 `json:"broadcaster_user_id"`
			Version           int
		}
	}
	if err := s.call(ctx, "GET", subscriptions+"?broadcaster_user_id="+strconv.FormatInt(uid, 10), nil, &old); err != nil {
		return err
	}
	wanted := types
	if s.cfg.Rewards {
		wanted = append(slices.Clone(types), rewardEvent)
	}
	ids := map[string]string{}
	found := map[string]bool{}
	for _, e := range old.Data {
		if e.ID != "" && e.UserID == uid && e.Method == "webhook" && e.Version == 1 && slices.Contains(wanted, e.Event) {
			ids[e.ID] = e.Event
			found[e.Event] = true
		}
	}
	list := []sub{}
	for _, name := range wanted {
		if !found[name] {
			list = append(list, sub{name, 1})
		}
	}
	if len(list) > 0 {
		var reply struct {
			Data []struct {
				Name, Error string
				Version     int
				ID          string `json:"subscription_id"`
			}
		}
		if err := s.call(ctx, "POST", subscriptions, map[string]any{"events": list, "method": "webhook", "broadcaster_user_id": uid}, &reply); err != nil {
			return err
		}
		for _, item := range reply.Data {
			if item.ID == "" || item.Error != "" || found[item.Name] || ids[item.ID] != "" || !slices.Contains(list, sub{item.Name, item.Version}) {
				continue
			}
			ids[item.ID] = item.Name
			found[item.Name] = true
			s.owned = append(s.owned, item.ID)
		}
	}
	// Never report success for an event-only connection without actual chat.
	if !found["chat.message.sent"] {
		return partner.ErrRejected
	}
	s.partial = len(found) != len(wanted)
	s.mu.Lock()
	s.active, s.user = ids, uid
	s.mu.Unlock()
	return nil
}

func (s *Server) unsubscribe(ctx context.Context) error {
	s.mu.Lock()
	s.active, s.user = nil, 0
	s.mu.Unlock()
	if len(s.owned) != 0 {
		q := url.Values{"id": s.owned}
		if err := s.call(ctx, "DELETE", subscriptions+"?"+q.Encode(), nil, nil); err != nil {
			return err
		}
		s.owned = nil
	}
	s.token = ""
	return nil
}
