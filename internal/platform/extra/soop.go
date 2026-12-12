package extra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const soopOrigin = "https://play.sooplive.com"
const soopGuestAPI = "https://live.sooplive.com/afreeca/player_live_api.php?bjid="
const soopOwnerAPI = "https://openapi.sooplive.com/broad/access/chatinfo"

var soopNode = regexp.MustCompile(`^chat-[0-9a-f]{8}\.sooplive\.com$`)
var soopNumber = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
var errSoopAccess = fmt.Errorf("SOOP 未开放此房间或授权已失效，请核对频道与访问权限：%w", chat.ErrAction)

type soopRoom struct {
	channel, broadcast, room, chatNo, address, ticket string
}

func (s *soopRoom) destination(owner, broadcast, number, host, port string) error {
	if owner != s.channel || !soopNumber.MatchString(broadcast) || !soopNumber.MatchString(number) ||
		!soopNode.MatchString(host) || port != "9000" {
		return protocolError
	}
	if s.broadcast != "" && s.broadcast != broadcast {
		return chat.ErrEnded
	}
	s.chatNo = number
	s.address = "wss://" + host + ":9001/Websocket/" + s.channel
	return nil
}

func soopForm(ctx context.Context, r *soopRoom, token string, out any) error {
	// Never send owner credentials to the public player API or to a redirect.
	address := soopGuestAPI + r.channel
	form := url.Values{
		"bid": {r.channel}, "bno": {r.broadcast}, "type": {"live"}, "player_type": {"html5"},
		"stream_type": {"common"}, "quality": {"HD"}, "mode": {"landing"}, "pwd": {""},
	}
	if token != "" {
		address, form = soopOwnerAPI, url.Values{"access_token": {token}}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return protocolError
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if token == "" {
		req.Header.Set("Origin", soopOrigin)
		req.Header.Set("Referer", soopOrigin+"/"+r.channel)
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("SOOP 暂时无法访问")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return errors.New("SOOP 服务暂时不可用")
	}
	if resp.StatusCode != http.StatusOK {
		return errSoopAccess
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, out) != nil {
		return protocolError
	}
	return nil
}

func (r *soopRoom) guest(ctx context.Context) error {
	var resp struct {
		Channel struct {
			Result, BNO, CHPT, ChatNo, Grade json.Number
			BJID, BPWD, CHDomain             string
			MinTier                          json.Number `json:"P_MIN_TIER"`
			Tier                             json.Number `json:"TIER_TYPE"`
		}
	}
	if err := soopForm(ctx, r, "", &resp); err != nil {
		return err
	}
	c := resp.Channel
	if c.Result == "0" {
		if r.broadcast != "" {
			return chat.ErrEnded
		}
		return chat.ErrWaiting
	}
	if c.Result != "1" || c.BPWD != "N" || c.Grade != "0" ||
		c.MinTier != "" && c.MinTier != "0" || c.Tier != "" && c.Tier != "0" {
		return errSoopAccess
	}
	return r.destination(c.BJID, string(c.BNO), string(c.ChatNo), strings.ToLower(c.CHDomain), string(c.CHPT))
}

func soopSecret(s string) bool {
	return s != "" && len(s) <= 2048 && strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) == -1
}

func (r *soopRoom) owner(ctx context.Context, token string) error {
	if !soopSecret(token) {
		return errSoopAccess
	}
	var resp struct {
		Result json.Number
		Data   []struct {
			ID, Key   string
			IP        string      `json:"chat_ip"`
			Port      json.Number `json:"chat_port"`
			Broadcast json.Number `json:"broad_no"`
			ChatNo    json.Number `json:"chat_no"`
		}
	}
	if err := soopForm(ctx, r, token, &resp); err != nil {
		return err
	}
	if result, err := resp.Result.Int64(); err != nil || result <= 0 || len(resp.Data) != 1 {
		return errSoopAccess
	}
	d := resp.Data[0]
	ip, err := netip.ParseAddr(d.IP)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || !soopSecret(d.Key) || d.ID != r.channel {
		return errSoopAccess
	}
	// SOOP issues the node as an IPv4 identifier. Connect to the canonical
	// TLS name only, never to an IP or arbitrary host from an API response.
	node := fmt.Sprintf("chat-%x.sooplive.com", ip.As4())
	if err := r.destination(d.ID, string(d.Broadcast), string(d.ChatNo), node, string(d.Port)); err != nil {
		return err
	}
	r.ticket = d.Key
	return nil
}

func soopTarget(room string) (soopRoom, error) {
	if _, err := rooms.Extra("soop", room); err != nil {
		return soopRoom{}, protocolError
	}
	channel, broadcast, _ := strings.Cut(room, "/")
	return soopRoom{channel: channel, broadcast: broadcast, room: room}, nil
}

func SoopWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	r, err := soopTarget(c.Room)
	if err != nil {
		return err
	}
	if err := r.guest(ctx); err != nil {
		return err
	}
	return r.session(ctx, time.Minute, emit, report)
}

func SoopOfficial(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	r, err := soopTarget(c.Room)
	if err != nil {
		return err
	}
	if c.ClientID != r.channel || c.Secret == nil {
		return errSoopAccess
	}
	if err := r.owner(ctx, c.Secret("credential")); err != nil {
		return err
	}
	return r.session(ctx, time.Minute, emit, report)
}
