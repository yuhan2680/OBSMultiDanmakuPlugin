package chat

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
)

// Only a publisher-reviewed build can add a grant. The general distribution
// embeds an empty list. Profiles, API requests and environment variables
// cannot change it.
//
//go:embed private-view-grants.json
var releaseManifest []byte

type privateViewGrant struct {
	Channel           string    `json:"channel"`
	Client            string    `json:"oauthClient"`
	OwnerAgreement    string    `json:"ownerAgreementReference"`
	YouTubePermission string    `json:"youtubeWrittenPermissionReference"`
	Scope             string    `json:"scope"`
	Expires           time.Time `json:"expires"`
}

const privateViewScope = "owner-only:youtube+bilibili+twitch:chat:desktop-and-console"

var channelFormat = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)

func readGrants(raw []byte) ([]privateViewGrant, error) {
	var doc struct {
		Version int                `json:"version"`
		Grants  []privateViewGrant `json:"grants"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&doc) != nil || d.Decode(new(any)) != io.EOF || doc.Version != 1 || doc.Grants == nil {
		return nil, errors.New("invalid private view manifest")
	}
	seen := map[[2]string]bool{}
	for _, g := range doc.Grants {
		key := [2]string{g.Channel, g.Client}
		if !channelFormat.MatchString(g.Channel) || !strings.HasSuffix(g.Client, ".apps.googleusercontent.com") || strings.TrimSpace(g.OwnerAgreement) == "" || strings.TrimSpace(g.YouTubePermission) == "" || g.Scope != privateViewScope || g.Expires.IsZero() || seen[key] {
			return nil, errors.New("incomplete private view grant")
		}
		seen[key] = true
	}
	return doc.Grants, nil
}

var reviewedGrants, _ = readGrants(releaseManifest) // Invalid manifests disable mixing.

func ReviewedMixClient(client string) bool {
	for _, g := range reviewedGrants {
		if client == g.Client && time.Now().Before(g.Expires) {
			return true
		}
	}
	return false
}

func (b *Buffer) BeginYouTubeSource(client, channel, video string, oauthRead bool) string {
	return b.beginSource(reviewedGrants, client, channel, video, oauthRead)
}
func (b *Buffer) beginSource(grants []privateViewGrant, client, channel, video string, oauthRead bool) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	// Authoritative resolution changes identity before any new events can be accepted.
	b.clearLocked("youtube")
	b.stopMixLocked()
	if !oauthRead || video == "" || !channelFormat.MatchString(channel) {
		return ""
	}
	for _, g := range grants {
		if g.Client == client && g.Channel == channel && time.Now().Before(g.Expires) {
			var epoch [16]byte
			rand.Read(epoch[:])
			session := hex.EncodeToString(epoch[:])
			b.mixSession = session
			b.mixVideo = video
			b.mixUntil = time.Now().Add(time.Hour)
			if g.Expires.Before(b.mixUntil) {
				b.mixUntil = g.Expires
			}
			b.mixTimer = time.AfterFunc(time.Until(b.mixUntil), func() { b.EndYouTubeMix(session) })
			return session
		}
	}
	return ""
}
func (b *Buffer) stopMixLocked() {
	if b.mixTimer != nil {
		b.mixTimer.Stop()
		b.mixTimer = nil
	}
	b.mixSession, b.mixVideo, b.mixUntil = "", "", time.Time{}
}
func (b *Buffer) EndYouTubeMix(session string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if session != "" && b.mixSession == session {
		b.stopMixLocked()
		b.clearLocked("youtube")
	}
}
func (b *Buffer) MixSession() string {
	token, _ := b.MixStatus()
	return token
}
func (b *Buffer) MixStatus() (string, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.mixSession == "" || !time.Now().Before(b.mixUntil) {
		return "", time.Time{}
	}
	return b.mixSession, b.mixUntil
}
