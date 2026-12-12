package extra

import (
	"errors"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestPicartoPublicEvents(t *testing.T) {
	var events []chat.Event
	collect := func(e chat.Event) { events = append(events, e) }
	for _, frame := range []string{
		`{"t":"c","c":42,"m":[{"t":"c","u":71,"id":"first","n":"viewer","m":"  hello "},{"_id":12,"u":"42","n":"Owner","m":"hi"}]}`,
		`{"type":"ct","messages":[{"t":"ct","n":"viewer","u":"71","rn":"Owner","x":3,"m":"yay"}]}`,
		`{"t":"c","m":{"t":"c","x":"20","v":1,"n":"hidden","anonymous":true,"u":17}}`,
		`{"t":"ns","m":{"n":"owner","sn":"viewer","md":"3"}}`,
		`{"t":"ns","m":{"n":"Owner","sn":"never","sg":true,"ag":1,"md":1}}`,
		`{"t":"rm","m":{"id":"first"}}`,
		`{"t":"cm","m":{"u":"71"}}`,
	} {
		if err := picartoFrame("Owner", "42", []byte(frame), collect); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 8 {
		t.Fatalf("got %d events", len(events))
	}
	a, b := events[0], events[1]
	if a.RoomID != "Owner" || a.Kind != "text" || a.Text != "hello" || a.AuthorName != "viewer" || a.AuthorID == "" || a.AuthorID == "71" || a.EventID == "" || a.EventID == "first" || a.Badges != "" || b.Badges != "主播" || b.EventID == "" {
		t.Fatal(a, b)
	}
	if a.EventID == pmiID("Elsewhere", "m", "first") || a.AuthorID == pmiID("Owner", "m", "71") {
		t.Fatal("unscoped identifiers")
	}
	if e := events[2]; e.Kind != "gift" || e.SourceUnits != "3 Chips" || e.Text != "yay" || e.AuthorID != a.AuthorID || e.Amount != nil {
		t.Fatal(e)
	}
	if e := events[3]; e.Kind != "gift" || e.SourceUnits != "20 Chips" || e.AuthorName != "" || e.AuthorID != "" {
		t.Fatal(e)
	}
	if e := events[4]; e.Kind != "subscription" || e.AuthorName != "viewer" || e.SourceUnits != "3 个月" {
		t.Fatal(e)
	}
	if e := events[5]; e.Kind != "subscription" || e.Text != "赠送订阅" || e.AuthorName != "" || e.SourceUnits != "1 个月" {
		t.Fatal(e)
	}
	if events[6].Clear != chat.ClearItem || events[6].RelatedID != a.EventID || events[7].Clear != chat.ClearUserComments || events[7].AuthorID != a.AuthorID {
		t.Fatal("retraction not bound to original public event")
	}
	buf := chat.NewBuffer()
	for _, e := range events {
		e.Platform = "picarto"
		buf.Publish(e)
	}
	for _, e := range buf.Snapshot("picarto") {
		if e.Text == "hello" {
			t.Fatal("retracted message still present")
		}
	}
}

func TestPicartoNoPrivateHistoryOrSpoofedEvents(t *testing.T) {
	reject := func(e chat.Event) { t.Error("unexpected event", e.Kind) }
	for _, frame := range []string{
		`{"type":"whisper","m":{"n":"a","m":"secret"}}`,
		`{"t":"c","type":"whisper","m":{"n":"a","m":"secret"}}`,
		`{"t":"system","m":{"t":"c","n":"a","m":"secret"}}`,
		`{"t":"c","p":1,"m":{"n":"a","m":"old"}}`,
		`{"t":"c","paginated":true,"m":{"n":"a","m":"old"}}`,
		`{"t":"c","c":"elsewhere","m":{"n":"a","m":"wrong"}}`,
		`{"t":"c","private":true,"m":{"n":"a","m":"secret"}}`,
		`{"t":"c","m":[null,{},{"n":"a","m":"secret","t":"w"},{"n":"a","m":"secret","type":"whisper"},{"n":"a","m":"secret","rn":"other"},{"n":"a","m":"wrong","c":"43"},{"n":"a","m":"hidden","hidden":1},{"t":"rm","id":"untrusted"}]}`,
		`{"t":"ct","m":[null,{},{"x":-1},{"x":0},{"x":3,"rn":"someoneElse"}]}`,
		`{"t":"ns","m":{"n":"somebodyElse","sn":"a"}}`,
		`{"t":"cm","m":{"u":false}}`,
		`{"t":"rm","m":{"id":""}}`,
	} {
		if err := picartoFrame("Owner", "42", []byte(frame), reject); err != nil {
			t.Fatal(err)
		}
	}
	for _, field := range []string{"private", "isPrivate", "is_private", "hidden", "whisper", "isWhisper", "p", "paginated"} {
		if err := picartoFrame("Owner", "42", []byte(`{"t":"c","m":{"n":"x","m":"secret","`+field+`":true}}`), reject); err != nil {
			t.Fatal(err)
		}
	}
	for _, frame := range []string{`{"t":"c","T":"w"}`, `{"t":"c","m":{},"messages":[]}`, `{"t":"c","m":{"hidden":true,"hidden":false}}`, `{"t":"c","m":[` + strings.Repeat("null,", 200) + "null]}", `[]`} {
		if err := picartoFrame("Owner", "42", []byte(frame), reject); err != protocolError {
			t.Fatal("malformed frame accepted")
		}
	}
	if err := picartoFrame("Owner", "42", []byte(`{"success":false,"code":"JWT_TOKEN"}`), reject); !errors.Is(err, chat.ErrAction) {
		t.Fatal(err)
	}
}
