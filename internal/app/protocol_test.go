package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestExtraProtocolIsolation(t *testing.T) {
	for _, site := range ExtraSites() {
		modes := map[string]bool{}
		for _, p := range site.Protocols {
			if !site.Supports(p.ID) || modes[p.ID] {
				t.Fatal("protocol mismatch", site.ID, p.ID)
			}
			modes[p.ID] = true
			if p.ID != "browser" {
				if adapter, ok := sourceFor(config.Target{ID: site.ID, Mode: p.ID}); !ok || adapter.run == nil {
					t.Fatal("missing adapter")
				}
			}
		}
		if !modes[site.Default] || !modes["browser"] || modes["official"] != site.Supports("official") {
			t.Fatal("site metadata", site.ID)
		}
		grant := site.ID == "kick" || site.ID == "twitcasting" || site.ID == "chzzk" || site.ID == "cime" || site.ID == "vklive"
		if site.CanFetchIngest != grant || grant && !modes["official"] {
			t.Fatal("stream key availability", site.ID)
		}
	}
	const platform = "twitcasting"
	real := sources[platform]["official"]
	defer func() { sources[platform]["official"] = real }()
	received := make(chan bool, 1)
	sources[platform]["official"] = source{run: func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		if c.Mode != "official" || c.ClientID != "example-account" || c.Secret("credential") != "example-private" || c.Secret("streamKey") != "" || c.Save != nil {
			t.Error("incorrect credential access")
		}
		report("CONNECTED", "")
		emit(chat.Event{RoomID: c.Room, EventID: "1", Kind: "text", Text: "hello"})
		received <- true
		<-ctx.Done()
		return ctx.Err()
	}}
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	ctx := t.Context()
	r, err := a.ConnectRoom(ctx, "default", "https://twitcasting.tv/a_b", true)
	if err != nil || r.Next != "browser" {
		t.Fatal(r, err)
	}
	k, err := a.BrowserChat("default", platform, "a_b", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	in := ProtocolEdit{Revision: a.store.Revision(), Platform: platform, Room: "a_b", Expected: "browser", Mode: "official", SessionOnly: true}
	if err = a.SetProtocol("default", in); err != nil {
		t.Fatal(err)
	}
	if _, err = a.BrowserChat("default", platform, "a_b", k, nil); err == nil {
		t.Fatal("stale browser session")
	}
	r, err = a.ConnectRoom(ctx, "default", r.URL, true)
	if err != nil || r.Next != "credentials" {
		t.Fatal("silently switched protocol", r, err)
	}
	if a.SetProtocol("default", in) == nil {
		t.Fatal("stale protocol edit")
	}
	in.Revision = a.store.Revision()
	in.Expected = "official"
	in.Account = "example-account"
	if a.SetProtocol("default", in) == nil {
		t.Fatal("partial edit")
	}
	in.Credential = "example-private"
	epoch := a.EmoteCache().Session
	if err = a.SetProtocol("default", in); err != nil {
		t.Fatal(err)
	}
	if epoch == a.EmoteCache().Session {
		t.Fatal("old emote cache still active after account change")
	}
	if err = a.Configure(a.Form()); err != nil {
		t.Fatal(err)
	}
	if err = a.ExtraAction("default", platform, "a_b", "connect"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-received:
	case <-time.After(time.Second):
		t.Fatal("missing official connection")
	}
	for _, v := range []any{a.Form(), a.Status(), a.ExportSettings(), a.Diagnostics()} {
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "example-account") || strings.Contains(string(b), "example-private") {
			t.Fatal("exposed credential")
		}
	}
	if events := a.Events.Snapshot(platform); len(events) != 1 || events[0].Protocol != "official" {
		t.Fatal(events)
	}
	in.Revision = a.store.Revision()
	in.Account, in.Credential, in.Mode = "", "", "browser"
	if err = a.SetProtocol("default", in); err != nil || len(a.Events.Snapshot(platform)) != 0 {
		t.Fatal("switch retained old messages", err)
	}
	if !store.Has(platform + "/credential") {
		t.Fatal("lost credentials before clear")
	}
	if err = a.ExtraAction("default", platform, "a_b", "remove"); err != nil || store.Has(platform+"/credential") || len(store.Settings().ExtraModes) != 0 {
		t.Fatal("removal retained credentials", err)
	}
}

func TestExtraStaleRoomAndAccount(t *testing.T) {
	a := newLocalFixture(t)
	const platform, profile = "twitcasting", "default"
	const link = "https://twitcasting.tv/alice"
	ctx := t.Context()
	if _, err := a.ConnectRoom(ctx, profile, link, true); err != nil {
		t.Fatal(err)
	}
	roomChoice := ProtocolChoice{Platform: platform, Room: "alice", Mode: "browser", Expected: "browser", Revision: a.store.Revision()}
	if _, err := a.ConnectRoom(ctx, profile, "https://twitcasting.tv/bob", true); err != nil {
		t.Fatal(err)
	}
	newer := a.store.Revision()
	for _, rev := range []string{roomChoice.Revision, ""} {
		roomChoice.Revision = rev
		if _, err := a.ConnectSelectedRoom(ctx, profile, link, true, false, &roomChoice); err == nil || a.store.Revision() != newer || a.store.Settings().Extra[platform] != "bob" {
			t.Fatal("old room replaced newer selection", err)
		}
	}
	in := ProtocolEdit{Platform: platform, Room: "bob", Expected: "browser", Mode: "official", SessionOnly: true, Revision: newer, Account: "app-one", Credential: "fixture-one"}
	if err := a.SetProtocol(profile, in); err != nil {
		t.Fatal(err)
	}
	in.Expected = "official"
	in.Revision = a.store.Revision()
	second := in
	second.Account, second.Credential = "app-two", "fixture-two"
	if err := a.SetProtocol(profile, second); err != nil {
		t.Fatal(err)
	}
	now := a.store.Revision()
	for _, rev := range []string{in.Revision, ""} {
		in.Revision = rev
		if a.SetProtocol(profile, in) == nil {
			t.Fatal("stale credentials replaced")
		}
		remove := ProtocolEdit{Platform: platform, Room: "bob", Expected: "official", Mode: "official", Clear: true, Revision: rev}
		if a.SetProtocol(profile, remove) == nil {
			t.Fatal("stale credential removal")
		}
		got, err := a.store.Get(platform + "/credential")
		if err != nil || got != second.Credential || a.store.Revision() != now {
			t.Fatal("credentials changed despite rejection")
		}
	}
	in.Revision = now
	if err := a.SetProtocol(profile, in); err != nil {
		t.Fatal(err)
	}
}

func TestProtocolBeforeConnection(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	choice := ProtocolChoice{Revision: a.store.Revision(), Platform: "kick", Room: "room", Mode: "official", Expected: "web"}
	connect := func(choice ProtocolChoice) (RoomConnection, error) {
		return a.ConnectSelectedRoom(t.Context(), "default", "https://kick.com/room", true, false, &choice)
	}
	for _, bad := range []ProtocolChoice{
		{Platform: "kick", Room: "room", Expected: "web", Mode: "poll"},
		{Platform: "kick", Room: "else", Expected: "web", Mode: "official"},
		{Platform: "douyu", Room: "room", Expected: "web", Mode: "browser"},
		{Platform: "kick", Room: "room", Expected: "official", Mode: "browser"},
	} {
		bad.Revision = a.store.Revision()
		if _, err := connect(bad); err == nil || len(store.Settings().Extra) > 0 {
			t.Fatal("stale or unsupported choice")
		}
	}
	if result, err := connect(choice); err != nil || result.Next != "credentials" || store.Settings().ExtraMode("kick") != "official" {
		t.Fatal(result, err)
	}
	in := ProtocolEdit{Revision: a.store.Revision(), Platform: "kick", Room: "room", Expected: "official", Mode: "official", SessionOnly: true, Account: "http://bad.example.org", Credential: strings.Repeat("A", 43)}
	if a.SetProtocol("default", in) == nil {
		t.Fatal("plaintext origin accepted")
	}
	in.Account = "https://relay.example.org"
	in.Credential = "test"
	if a.SetProtocol("default", in) == nil {
		t.Fatal("invalid pairing key")
	}
	in.Credential = strings.Repeat("A", 43)
	if err = a.SetProtocol("default", in); err != nil {
		t.Fatal(err)
	}
	if _, err = connect(choice); err == nil {
		t.Fatal("accepted stale preview")
	}
	choice.Expected = "official"
	choice.Mode = "browser"
	choice.Revision = a.store.Revision()
	if result, err := connect(choice); err != nil || result.Next != "browser" {
		t.Fatal(result, err)
	}
}

func TestAltstreamWithoutCredentials(t *testing.T) {
	const id = "altstream"
	if len(config.SecretNames(id)) != 0 {
		t.Fatal("public source registered credentials")
	}
	for _, mode := range []string{"official", "poll"} {
		t.Run(mode, func(t *testing.T) {
			old := sources[id][mode]
			defer func() { sources[id][mode] = old }()
			seen := make(chan bool, 1)
			sources[id][mode] = source{run: func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
				if c.Room != "artist" || c.Mode != mode || c.ClientID != "" || c.Secret != nil || c.Save != nil || c.Creator != nil {
					t.Error("unexpected credential access")
				}
				report("CONNECTED", "")
				emit(chat.Event{Kind: "text", EventID: "1", RoomID: c.Room, Text: "fixture"})
				seen <- true
				<-ctx.Done()
				return ctx.Err()
			}}
			store, err := config.Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			a := New(store, nil)
			defer a.Close()
			choice := ProtocolChoice{Platform: id, Room: "artist", Mode: mode, Expected: "official", Revision: store.Revision()}
			r, err := a.ConnectSelectedRoom(t.Context(), "default", "https://altstream.online/ARTIST/chat", true, false, &choice)
			if err != nil || r.Next != "connecting" {
				t.Fatal(r, err)
			}
			select {
			case <-seen:
			case <-time.After(2 * time.Second):
				t.Fatal("public connection not started")
			}
			rows := a.Events.Snapshot(id)
			if len(rows) != 1 || rows[0].Protocol != mode {
				t.Fatal("wrong source label")
			}
			edit := ProtocolEdit{Revision: store.Revision(), Platform: id, Room: "artist", Expected: mode, Mode: "official", Account: "forbidden", Credential: "no-credential"}
			if a.SetProtocol("default", edit) == nil || store.Has(id+"/account") || store.Has(id+"/credential") {
				t.Fatal("saved credentials for public-only source")
			}
		})
	}
}

func TestPicartoChannelGrant(t *testing.T) {
	checkChannelGrant(t, "picarto", "https://picarto.tv/chatpopout/", "Artist", "OtherArtist", "fixture-pmi-credential")
}

func TestRumbleStreamGrant(t *testing.T) {
	checkChannelGrant(t, "rumble", "https://rumble.com/chat/popup/", "60729383", "297068996", "https://rumble.com/-livestream-api/get-data?key=fixture-credential")
}

func checkChannelGrant(t *testing.T, id, base, room, other, credential string) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	open := func(room string) {
		t.Helper()
		r, err := a.ConnectRoom(t.Context(), "default", base+room, true)
		if err != nil || r.Next != "credentials" || r.Room.Room != room || store.Settings().ExtraMode(id) != "official" {
			t.Fatal(r, err)
		}
	}
	open(room)
	in := ProtocolEdit{Revision: store.Revision(), Platform: id, Room: room, Expected: "official", Mode: "official", Credential: "invalid?value"}
	if a.SetProtocol("default", in) == nil || store.Has(id+"/credential") {
		t.Fatal("accepted a malformed grant")
	}
	in.Credential = credential
	in.Account = "AnotherChannel"
	if a.SetProtocol("default", in) == nil {
		t.Fatal("accepted a different account")
	}
	in.Account = ""
	if err := a.SetProtocol("default", in); err != nil {
		t.Fatal(err)
	}
	if name, err := store.Get(id + "/account"); err != nil || name != room || !store.Temporary(id+"/credential") || !store.Temporary(id+"/account") || !a.extraReady(store.Settings())[id] {
		t.Fatal("token not in scoped session")
	}
	for _, v := range []any{a.Form(), a.Status(), a.ExportSettings(), a.Diagnostics()} {
		if raw, err := json.Marshal(v); err != nil || strings.Contains(string(raw), in.Credential) || strings.Contains(string(raw), "fixture-") {
			t.Fatal("credential exposed")
		}
	}
	a.Events.Publish(chat.Event{Platform: id, RoomID: room, Text: "live", Kind: "text"})
	if id == "picarto" {
		if data, err := a.ChatExport("default", store.Revision(), id); err == nil || len(data) > 0 {
			t.Fatal("chat exported")
		}
	}
	open(other)
	if store.Has(id+"/credential") || store.Has(id+"/account") || len(a.Events.Snapshot(id)) > 0 || a.extraReady(store.Settings())[id] {
		t.Fatal("token or events survived room change")
	}
}

func TestSoopChannelTokenAndBrowserPinning(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	open := func(room, expected, mode string) {
		t.Helper()
		choice := ProtocolChoice{Revision: a.store.Revision(), Platform: "soop", Room: room, Mode: mode, Expected: expected}
		r, err := a.ConnectSelectedRoom(t.Context(), "default", "https://play.sooplive.com/"+room, true, false, &choice)
		if err != nil || mode == "official" && r.Next != "credentials" {
			t.Fatal(r, err)
		}
	}
	open("owner/123", "web", "official")
	in := ProtocolEdit{Revision: a.store.Revision(), Platform: "soop", Room: "owner/123", Expected: "official", Mode: "official", Account: "other", Credential: "session-fixture"}
	if a.SetProtocol("default", in) == nil {
		t.Fatal("accepted a different account")
	}
	in.Account = ""
	if err := a.SetProtocol("default", in); err != nil {
		t.Fatal(err)
	}
	if s, err := store.Get("soop/account"); err != nil || s != "owner" || !a.extraReady(store.Settings())["soop"] {
		t.Fatal("credential not scoped to owner")
	}
	if b, err := json.Marshal(a.Status()); err != nil || strings.Contains(string(b), in.Credential) {
		t.Fatal("token echoed in status")
	}
	open("other", "official", "official")
	if store.Has("soop/account") || store.Has("soop/credential") {
		t.Fatal("owner token survived channel change")
	}
	open("other", "official", "browser")
	session, err := a.BrowserChat("default", "soop", "other", "", nil)
	if err != nil || session == "" {
		t.Fatal(err)
	}
	if _, err := a.BrowserChat("default", "soop", "other/234", session, []BrowserEntry{}); err != nil {
		t.Fatal("failed to bind current broadcast", err)
	}
	for _, room := range []string{"other/567", "owner/234", "other", "other/0"} {
		if _, err := a.BrowserChat("default", "soop", room, session, []BrowserEntry{}); err == nil {
			t.Fatal("unexpected room change", room)
		}
	}
	if _, err := a.BrowserChat("default", "soop", "other/234", session, []BrowserEntry{{Author: "name", Text: "hello"}}); err != nil {
		t.Fatal(err)
	}
	if got := a.Events.Snapshot("soop"); len(got) != 1 || got[0].RoomID != "other" {
		t.Fatal("browser event not routed to configured room")
	}
	open("other/567", "browser", "browser")
	for _, room := range []string{"other/234", "other", "owner/567"} {
		if _, err := a.BrowserChat("default", "soop", room, "", nil); err == nil {
			t.Fatal("accepted an unpinned broadcast")
		}
	}
}

func TestBrowserEventsBoundedAndRetractable(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	_, err = a.ConnectRoom(t.Context(), "default", "https://showlive.tw/2024/viewfile.php?id=42", true)
	if err != nil {
		t.Fatal(err)
	}
	send := func(key string, batch []BrowserEntry) (string, error) {
		return a.BrowserChat("default", "showlive", "42", key, batch)
	}
	session, err := send("", nil)
	if err != nil {
		t.Fatal(err)
	}
	original := BrowserEntry{EventID: "visible", Author: "fixture", Text: "content", Kind: "super_chat", Badges: "Gold", Amount: &chat.Money{Decimal: "12.30", Currency: "TWD"}, SourceUnits: "2 gifts", Emotes: "[x]"}
	for _, bad := range []BrowserEntry{{Kind: "redacted"}, {Kind: "deletion"}, {Text: strings.Repeat("A", 2049)}, {Amount: &chat.Money{Decimal: "NaN", Currency: "TWD"}}} {
		if _, err = send(session, []BrowserEntry{original, bad}); err == nil || len(a.Events.Snapshot("showlive")) != 0 {
			t.Fatal("bad batch partially committed")
		}
	}
	if _, err = send(session, []BrowserEntry{original, original}); err != nil {
		t.Fatal(err)
	}
	if v := a.Events.Snapshot("showlive"); len(v) != 1 || v[0].Amount.Decimal != "12.30" || v[0].Badges != "Gold" || v[0].Emotes != "[x]" {
		t.Fatal(v)
	}
	if _, err = send(session, []BrowserEntry{{Kind: "deletion", RelatedID: "visible", Text: "old"}, original}); err != nil {
		t.Fatal(err)
	}
	if v := a.Events.Snapshot("showlive"); len(v) != 1 || v[0].Kind != "deletion" || strings.Contains(v[0].Text, "old") {
		t.Fatal("retraction not applied", v)
	}
}
