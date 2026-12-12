package extra

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestShowroomPublicAccessAndPinnedSession(t *testing.T) {
	const profile = `{"room_id":44,"room_url_key":"alias"}`
	const status = `{"room_id":44,"room_url_key":"alias","is_live":true,"started_at":1600000000,"live_id":11,"broadcast_host":"online.showroom-live.com","broadcast_key":"public:channel"}`
	const open = `{"room_id":44,"live_id":11,"premium_room_type":0,"age_verification_status":0}`
	for _, tc := range []struct {
		name, profile, status, info string
		changed                     bool
		want                        error
	}{
		{"foreign profile", strings.Replace(profile, "44", "55", 1), status, open, false, chat.ErrAction},
		{"alias reassigned", profile, strings.Replace(status, "44", "55", 1), open, false, chat.ErrAction},
		{"different alias", profile, strings.Replace(status, "alias", "other", 1), open, false, chat.ErrAction},
		{"missing start", profile, strings.Replace(status, "1600000000", "0", 1), open, false, chat.ErrAction},
		{"other room", profile, status, strings.Replace(open, "44", "55", 1), false, chat.ErrAction},
		{"no gate information", profile, status, `{"room_id":44,"live_id":11}`, false, chat.ErrAction},
		{"paid", profile, status, strings.Replace(open, `"premium_room_type":0`, `"premium_room_type":1`, 1), false, chat.ErrAction},
		{"age restricted", profile, status, strings.Replace(open, `"age_verification_status":0`, `"age_verification_status":1`, 1), false, chat.ErrAction},
		{"ended", profile, status, strings.Replace(open, "11", "0", 1), false, chat.ErrEnded},
		{"new broadcast", profile, status, strings.Replace(open, "11", "12", 1), true, chat.ErrEnded},
		{"access changed", profile, status, strings.Replace(open, `"premium_room_type":0`, `"premium_room_type":1`, 1), true, chat.ErrAction},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := 0
			useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "www.showroom-live.com" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected host or auth")
				}
				switch r.URL.RequestURI() {
				case "/api/room/profile?room_id=44":
					return fixtureResponse(200, tc.profile), nil
				case "/api/room/status?room_url_key=alias":
					return fixtureResponse(200, tc.status), nil
				case "/api/live/live_info?room_id=44":
					if tc.changed && pages == 0 {
						return fixtureResponse(200, open), nil
					}
					return fixtureResponse(200, tc.info), nil
				case "/api/live/comment_log?room_id=44":
					pages++
					if !tc.changed || pages != 1 {
						t.Fatal("fetched restricted or switched room")
					}
					return fixtureResponse(200, `{"comment_log":[{"user_id":1,"created_at":1600000001,"comment":"different live"}]}`), nil
				default:
					t.Fatal("unexpected path", r.URL.Path)
				}
				return nil, errors.New("unexpected request")
			})
			noEvent := func(chat.Event) { t.Fatal("unverified room data escaped") }
			noStatus := func(string, string) { t.Fatal("reported an unverified session") }
			config := chat.Config{Room: "id_44"}
			if err := Showroom(t.Context(), config, noEvent, noStatus); !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
			if !tc.changed {
				if err := ShowroomLive(t.Context(), config, noEvent, noStatus); !errors.Is(err, tc.want) {
					t.Fatal(err)
				}
			} else if pages != 1 {
				t.Fatal("did not validate a fetched page")
			}
		})
	}
}

func TestShowroomConsistentMetadata(t *testing.T) {
	const raw = `{"t":1,"u":3,"ac":"name","cm":"sample","cl":28,"created_at":12345678}`
	live, ok := srEvent([]byte(raw), "channel", nil)
	poll := srComment{UID: "3", Name: "name", Comment: "sample", Level: 28, Created: 12345678}.event("channel")
	if !ok || live != poll || live.Badges != "Lv. 28" {
		t.Fatal("mismatching page and live event")
	}
	if srLevel(-1) != "" || srLevel(0) != "" || srLevel(1000000) != "" {
		t.Fatal("invalid level")
	}
}
