package niconico

import (
	"bytes"
	"errors"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"google.golang.org/protobuf/encoding/protowire"
	"math"
	"testing"
)

func TestAudienceNotifications(t *testing.T) {
	join := func(p ...[]byte) []byte { return bytes.Join(p, nil) }
	str := func(i protowire.Number, s string) []byte { return data(i, []byte(s)) }
	notice := func(kind, flag uint64) []byte { return join(num(1, kind), str(2, "notice"), num(4, flag)) }
	tests := []struct {
		name                             string
		id                               protowire.Number
		payload                          []byte
		kind, text, author, units, badge string
	}{
		{"legacy emote", 7, str(3, "拍手"), "emotion", "拍手", "", "", ""},
		{"legacy support", 7, str(9, "support"), "membership", "support", "", "", ""},
		{"legacy level", 7, str(10, "level"), "level_up", "level", "", "", ""},
		{"public emote", 23, notice(2, 1), "emotion", "notice", "", "", ""},
		{"support", 23, notice(7, 1), "membership", "notice", "", "", ""},
		{"level up", 23, notice(8, 1), "level_up", "notice", "", "", ""},
		{"follow", 23, notice(9, 1), "follow", "notice", "", "", ""},
		{"goal", 23, notice(10, 1), "promotion", "notice", "", "", ""},
		{"hidden", 23, join(notice(9, 0), num(3, 1)), "", "", "", "", ""},
		{"other", 23, notice(99, 1), "", "", "", "", ""},
		{"moderator", 18, str(1, "private"), "", "", "", "", ""},
		{"gift", 8, join(str(3, "Yui"), num(4, 777), num(7, 2), str(6, "桜"), str(5, "応援")), "gift", "桜 · 応援", "Yui", "777 pt", "貢献度 2位"},
		{"negative", 8, join(str(6, "桜"), num(4, math.MaxUint64), num(7, math.MaxUint64)), "gift", "桜", "", "", ""},
		{"bad wire point", 8, join(str(6, "桜"), str(4, "777")), "gift", "桜", "", "", ""},
		{"latest", 9, data(1, join(data(1, join(str(1, "A"), num(2, 80), str(3, "Go"))), data(2, str(1, "B")), num(3, 1800))), "promotion", "Go", "A", "80 pt", ""},
		{"no message", 9, data(1, data(1, str(1, "A"))), "promotion", "ニコニ広告", "A", "", ""},
		{"ranking only", 9, data(1, join(data(2, str(1, "B")), num(3, 1800))), "", "", "", "", ""},
		{"v1", 9, data(2, join(num(1, 1880), str(2, "広告"))), "promotion", "広告", "", "合計 1880 pt", ""},
		{"negative total", 9, data(2, join(num(1, math.MaxUint64), str(2, "広告"))), "promotion", "広告", "", "", ""},
		{"redacted user", 20, join(str(1, "test"), num(5, 349), data(6, []byte{0xff})), "text", "test", "匿名", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []chat.Event
			err := frames(t.Context(), bytes.NewReader(messageFrame(tt.id, "id", tt.payload)), func(v []byte) error {
				return message(v, "lv1", func(e chat.Event) { got = append(got, e) })
			})
			if err != nil {
				t.Fatal(err)
			}
			if tt.kind == "" {
				if len(got) != 0 {
					t.Fatal(got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatal(got)
			}
			e := got[0]
			if e.Kind != tt.kind || e.AuthorName != tt.author || e.AuthorID != "" || e.Text != tt.text || e.SourceUnits != tt.units || e.Amount != nil || e.Badges != tt.badge || e.RoomID != "lv1" || e.EventID != "id" || e.PublishedAt.Unix() != 1700000000 {
				t.Fatalf("%+v", e)
			}
		})
	}
}

func TestOriginGuardBeforeNotificationsAndProgramEnd(t *testing.T) {
	emit := func(chat.Event) { t.Fatal("unexpected event") }
	foreign := data(1, data(3, data(1, num(1, 123))))
	end := data(4, data(9, num(1, 1)))
	for _, payload := range [][]byte{end, data(2, data(7, data(9, []byte("support"))))} {
		if err := message(append(foreign, payload...), "lv456", emit); err != nil {
			t.Fatal(err)
		}
	}
	if err := message(append(foreign, end...), "lv123", emit); !errors.Is(err, errEnded) {
		t.Fatal(err)
	}
	for _, ad := range [][]byte{data(1, []byte{0xff}), data(1, data(1, []byte{0xff})), data(2, []byte{0xff})} {
		if err := message(data(2, data(9, ad)), "lv123", emit); !errors.Is(err, errFormat) {
			t.Fatal(err)
		}
	}
}
