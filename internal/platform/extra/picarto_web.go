package extra

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

var picartoGuestAccess = fmt.Errorf("Picarto 访客连接不可用，请核对本场许可与公开状态：%w", chat.ErrAction)

// The pop-out is a separate, one-session viewer connection. It never
// receives an account, a bot credential or a user-selected server.
func PicartoWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	return runPicartoViewer(ctx, c, emit, report, 30*time.Second)
}

func runPicartoViewer(ctx context.Context, c chat.Config, emit Emit, report Report, period time.Duration) error {
	if _, err := rooms.Extra("picarto", c.Room); err != nil || !c.DirectReadApproved || c.Mode != "web" || c.Secret != nil || c.OptionalSecret != nil || c.Save != nil || c.ClientID != "" || c.Dock != (chat.DockPorts{}) {
		return picartoGuestAccess
	}
	channel, err := picartoCheck(ctx, c.Room)
	if err != nil {
		return guestPicartoError(ctx, err)
	}
	raw, _ := json.Marshal(map[string]any{
		"query":     "query Viewer($room: String) { generateJwtToken(channel_name: $room) { key } }",
		"variables": map[string]string{"room": channel.Name},
	})
	var reply struct {
		Data struct {
			GenerateJWTToken struct {
				Key string `json:"key"`
			} `json:"generateJwtToken"`
		} `json:"data"`
		Errors []json.RawMessage `json:"errors"`
	}
	err = requestWithDecoder(ctx, "https://ptvintern.picarto.tv/ptvapi", raw, func(b []byte) error {
		if len(b) > 32<<10 || !viewerDocument(b) {
			return protocolError
		}
		return json.Unmarshal(b, &reply)
	})
	token := reply.Data.GenerateJWTToken.Key
	if err != nil || len(reply.Errors) > 0 || !guestPicartoKey(token, channel) {
		return guestPicartoError(ctx, picartoGuestAccess)
	}
	since := time.Now().UnixMilli()
	ws, err := dial(ctx, "wss://chat.picarto.tv/chat/token="+token, "https://picarto.tv")
	if err != nil {
		return guestPicartoError(ctx, err)
	}
	defer ws.CloseNow()
	ws.SetReadLimit(512 << 10)
	// An upgraded socket can still contain a refusal or a closed room.
	opening, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var first []chat.Event
	for {
		kind, b, readErr := ws.Read(opening)
		if readErr != nil || kind != websocket.MessageText {
			return guestPicartoError(ctx, picartoGuestAccess)
		}
		err = decodePicartoFrame(c.Room, channel.ID.String(), b, since, func(e chat.Event) { first = append(first, e) })
		if err != nil {
			return guestPicartoError(ctx, err)
		}
		var header pmiPublic
		if json.Unmarshal(b, &header) != nil {
			return picartoGuestAccess
		}
		if len(first) > 0 || header.allows(channel.ID.String(), c.Room) && (header.kind() == "stream" || header.kind() == "ur") {
			break
		}
	}
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	report("CONNECTED", "")
	for _, event := range first {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		emit(event)
	}
	return guestPicartoError(ctx, picartoRead(ctx, ws, c.Room, channel, since, emit, period))
}

func guestPicartoError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, chat.ErrEnded) {
		return err
	}
	return picartoGuestAccess
}

// Only forward the anonymous key issued over HTTPS to the fixed Picarto
// chat host. These checks reject account grants and malformed URL parts.
// Cryptographic verification belongs to Picarto's WebSocket server.
func guestPicartoKey(value string, c picartoChannel) bool {
	if len(value) > 4096 {
		return false
	}
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return false
	}
	segment := func(v string) []byte {
		raw, err := base64.RawURLEncoding.Strict().DecodeString(v)
		if err != nil || base64.RawURLEncoding.EncodeToString(raw) != v {
			return nil
		}
		return raw
	}
	header, claims := segment(parts[0]), segment(parts[1])
	var alg struct {
		Algorithm string `json:"alg"`
	}
	var grant struct {
		User    json.RawMessage `json:"userId"`
		Channel json.RawMessage `json:"channelId"`
		Name    string          `json:"channelName"`
		Expires json.RawMessage `json:"exp"`
	}
	if len(segment(parts[2])) != 32 || !viewerDocument(header) || !viewerDocument(claims) || json.Unmarshal(header, &alg) != nil || alg.Algorithm != "HS256" || json.Unmarshal(claims, &grant) != nil {
		return false
	}
	if stringOrUint(grant.User) != "0" || grant.Name != "" && !strings.EqualFold(grant.Name, c.Name) || len(grant.Channel) != 0 && stringOrUint(grant.Channel) != c.ID.String() {
		return false
	}
	if len(grant.Expires) != 0 {
		deadline, err := strconv.ParseInt(stringOrUint(grant.Expires), 10, 64)
		if err != nil || deadline <= time.Now().Unix() {
			return false
		}
	}
	return true
}

// A change of public stream identity must end this grant. Never inspect
// linked rooms or use the user list as a source of chat events.
func guestPicartoStream(room, id string, raw, alternative json.RawMessage) error {
	if len(raw) != 0 && len(alternative) != 0 {
		return protocolError
	}
	if len(raw) == 0 {
		raw = alternative
	}
	var stream struct {
		ID      json.RawMessage `json:"id"`
		Name    string          `json:"name"`
		Online  *bool           `json:"online"`
		Private json.RawMessage `json:"private"`
		Adult   json.RawMessage `json:"adult"`
		Locked  json.RawMessage `json:"isPrivate"`
	}
	if json.Unmarshal(raw, &stream) != nil || stringOrUint(stream.ID) != id || stream.Name != "" && !strings.EqualFold(stream.Name, room) || viewerFlag(stream.Adult) || viewerFlag(stream.Private) || viewerFlag(stream.Locked) {
		return picartoGuestAccess
	}
	if stream.Online != nil && !*stream.Online {
		return chat.ErrEnded
	}
	return nil
}

func guestPicartoLine(frame, line pmiPublic, since int64) bool {
	if len(frame.Timestamp) == 0 && len(line.Timestamp) == 0 && frame.kind() != "rm" && frame.kind() != "cm" {
		return false
	}
	if len(line.Channel) == 0 && len(frame.Channel) == 0 {
		return false
	}
	for _, stamp := range []json.RawMessage{frame.Timestamp, line.Timestamp} {
		if len(stamp) == 0 {
			continue
		}
		ms, err := strconv.ParseInt(stringOrUint(stamp), 10, 64)
		if err != nil || ms < since || ms > time.Now().Add(time.Minute).UnixMilli() {
			return false
		}
	}
	return true
}
