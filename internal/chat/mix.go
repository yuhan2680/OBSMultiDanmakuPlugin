package chat

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
)

var channelFormat = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
var ErrMixSource = errors.New("当前 YouTube 频道或连接已更改，请重新核对")

// MixCandidate identifies an active OAuth chat. Its presence only allows the
// owner to request private grouping. It grants no right to aggregate data.
type MixCandidate struct {
	Connection string `json:"connection"`
	Client     string `json:"client"`
	Channel    string `json:"channel"`
	Video      string `json:"video"`
}

func freshEpoch() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (b *Buffer) BeginYouTubeSource(client, channel, video string, oauthRead bool) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopMixLocked()
	b.clearLocked("youtube")
	b.candidate = MixCandidate{}
	if !oauthRead || video == "" || !channelFormat.MatchString(channel) || !strings.HasSuffix(client, ".apps.googleusercontent.com") {
		return ""
	}
	b.candidate = MixCandidate{freshEpoch(), client, channel, video}
	return b.candidate.Connection
}

func (b *Buffer) MixCandidate() MixCandidate {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.candidate
}

// The app calls this only after explicit, owner-only consent and fresh Google
// verification. The connection comparison also covers reconnects during I/O.
func (b *Buffer) GrantYouTubeMix(expected MixCandidate, until time.Time) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if expected.Connection == "" || expected != b.candidate || time.Until(until) <= 0 {
		return "", ErrMixSource
	}
	if b.mixSession != "" && time.Now().Before(b.mixUntil) {
		return b.mixSession, nil
	}
	if max := time.Now().Add(time.Hour); until.After(max) {
		until = max
	}
	b.stopMixLocked()
	b.clearLocked("youtube")
	session := freshEpoch()
	b.mixSession, b.mixVideo, b.mixUntil = session, expected.Video, until
	b.mixTimer = time.AfterFunc(time.Until(until), func() { b.EndYouTubeMix(session) })
	return session, nil
}

func (b *Buffer) stopMixLocked() {
	if b.mixTimer != nil {
		b.mixTimer.Stop()
		b.mixTimer = nil
	}
	b.mixSession, b.mixVideo, b.mixUntil = "", "", time.Time{}
}

// ForgetSource ends the identity as well as purging its data on account and
// profile changes. The ordinary clear-history action preserves the connection.
func (b *Buffer) ForgetSource(platform string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if platform == "youtube" {
		b.candidate = MixCandidate{}
		b.stopMixLocked()
	}
	b.clearLocked(platform)
}

func (b *Buffer) EndYouTubeSource(connection string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if connection == "" || connection != b.candidate.Connection {
		return
	}
	b.candidate = MixCandidate{}
	if b.mixSession != "" {
		b.stopMixLocked()
		b.clearLocked("youtube")
	}
}

func (b *Buffer) EndYouTubeMix(session string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if session != "" && session == b.mixSession {
		b.stopMixLocked()
		b.clearLocked("youtube")
	}
}

func (b *Buffer) MixSession() string { s, _ := b.MixStatus(); return s }
func (b *Buffer) MixStatus() (string, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.mixSession == "" || !time.Now().Before(b.mixUntil) {
		return "", time.Time{}
	}
	return b.mixSession, b.mixUntil
}
