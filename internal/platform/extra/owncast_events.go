package extra

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"golang.org/x/net/html"
)

var owncastID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Only consume the server's rendered chat body. The raw version can include
// moderation-filtered text. Neither the source HTML, user history, scopes nor
// external image addresses belong in chat.Event.
type owncastMessage struct {
	Type, ID, Body, ServerURL           string
	IDs                                 []string
	Timestamp                           time.Time
	Visible                             *bool
	Hidden, Private, Whisper, IsPrivate bool
	HiddenAt                            json.RawMessage
	User                                struct {
		ID, DisplayName string
		IsBot           bool
		DisabledAt      json.RawMessage
	}
}

func owncastText(body string) (string, string) {
	z := html.NewTokenizer(strings.NewReader(body))
	var out strings.Builder
	var emotes []string
	for {
		kind := z.Next()
		switch kind {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return "", ""
			}
			return strings.Join(strings.Fields(out.String()), " "), strings.Join(emotes, " ")
		case html.TextToken:
			out.Write(z.Text())
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			token := z.Token()
			switch token.Data {
			case "p", "br", "li", "ol", "ul", "blockquote", "pre", "div":
				out.WriteByte(' ')
			case "a", "span", "code", "strong", "em", "b", "i", "del", "s", "u", "sup", "sub", "mark", "small", "img":
			default:
				// Unknown tags can contain non-display content.
				return "", ""
			}
			var alt string
			for _, attr := range token.Attr {
				if attr.Key == "hidden" || attr.Key == "aria-hidden" && attr.Val == "true" {
					return "", ""
				}
				if attr.Key == "alt" {
					alt = strings.TrimSpace(attr.Val)
				}
			}
			if token.Data == "img" && kind != html.EndTagToken && len(alt) > 0 && len(alt) <= 128 {
				out.WriteString(alt)
				if len(emotes) < 24 && len(strings.Fields(alt)) == 1 {
					emotes = append(emotes, alt)
				}
			}
		}
		if out.Len() > 8192 {
			return "", ""
		}
	}
}

func (m *owncastMessage) events(room, kind string) []chat.Event {
	if m.Visible == nil {
		return nil
	}
	if kind == "VISIBILITY-UPDATE" || kind == "CHAT" && !*m.Visible {
		// Deletions can arrive first when Owncast uses concurrent webhook workers.
		if *m.Visible {
			return nil
		}
		ids := m.IDs
		if kind == "CHAT" {
			ids = []string{m.ID}
		}
		if len(ids) > 512 {
			return nil
		}
		result := make([]chat.Event, 0, len(ids))
		for _, id := range ids {
			if owncastID.MatchString(id) {
				result = append(result, chat.Event{RoomID: room, Clear: chat.ClearItem, RelatedID: id})
			}
		}
		return result
	}
	if kind != "CHAT" || m.Hidden || m.Private || m.IsPrivate || m.Whisper || viewerFlag(m.HiddenAt) || viewerFlag(m.User.DisabledAt) || !owncastID.MatchString(m.ID) || strings.TrimSpace(m.User.DisplayName) == "" || m.Timestamp.IsZero() {
		return nil
	}
	text, emotes := owncastText(m.Body)
	if text == "" {
		return nil
	}
	e := chat.Event{RoomID: room, EventID: m.ID, PublishedAt: m.Timestamp.UTC(), Kind: "text", AuthorName: strings.TrimSpace(m.User.DisplayName), Text: text, Emotes: emotes}
	if m.User.IsBot {
		e.Badges = "BOT"
	}
	return []chat.Event{e}
}

// OwncastWebhook decodes a signed delivery after the local receiver has
// verified its signature. Bind the server's configured public URL to the
// selected room. A webhook for a different instance must not reach this feed.
func OwncastWebhook(body []byte, room string) ([]chat.Event, bool) {
	var w struct {
		Type      string
		EventData owncastMessage
	}
	if !viewerDocument(body) || json.Unmarshal(body, &w) != nil || strings.TrimSuffix(w.EventData.ServerURL, "/") != "https://"+room {
		return nil, false
	}
	return w.EventData.events(room, w.Type), true
}
