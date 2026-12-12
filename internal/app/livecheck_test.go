package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
)

func TestLiveCheckOnlyCountsAuthenticatedOfficialSources(t *testing.T) {
	store, err := config.OpenLiveCheck(t.TempDir(), 17183)
	if err != nil {
		t.Fatal(err)
	}
	a := NewAtPort(store, nil, 17864)
	defer a.Close()
	settings := store.Settings()
	for i, tgt := range settings.Targets {
		if tgt.ID == "bilibili" {
			settings.Targets[i].AppID = "44556324"
			settings.Targets[i].Approved = true
		} else {
			settings.Targets[i].ClientID = "private-app-name"
		}
		settings.Targets[i].Label = "private-channel-label"
	}
	const secret = "private-account-credential"
	if err := store.Update(&settings, map[string]string{"twitch/token": secret, "youtube/token": secret, "obs/key": secret}, false); err != nil {
		t.Fatal(err)
	}
	if !store.Temporary("obs/key") || !store.Temporary("twitch/token") || !a.Form().SessionOnly {
		t.Fatal("test account was persisted")
	}
	a.mu.Lock()
	for _, id := range config.IDs {
		a.states[id] = State{"CONNECTED", "private-channel-detail"}
	}
	a.mu.Unlock()
	now := time.Now().Add(time.Second)
	a.sampleCheck(now)
	if !a.Check.Snapshot().Chat.Active {
		t.Fatal("official chat not counted")
	}
	for _, tgt := range settings.Targets {
		test := tgt
		switch test.ID {
		case "youtube":
			test.PublicAPIKey = true
			if officialChat(test) {
				t.Fatal("YouTube API key counted as OAuth")
			}
			test.PublicAPIKey = false
			test.Mode = "web"
		case "twitch":
			test.Mode = "irc"
		case "bilibili":
			test.Approved = false
			if officialChat(test) {
				t.Fatal("absent approval counted")
			}
			test.Mode = "web"
		}
		if officialChat(test) {
			t.Fatal("alternate source counted as official")
		}
	}
	if err := store.Update(nil, map[string]string{"youtube/token": ""}, false); err != nil {
		t.Fatal(err)
	}
	a.sampleCheck(now.Add(time.Second))
	snapshot := a.Check.Snapshot()
	if snapshot.Chat.Active || snapshot.Channels["youtube"].Chat.Active || !snapshot.Channels["twitch"].Chat.Active {
		t.Fatal("missing OAuth token counted")
	}
	for _, event := range []chat.ProjectStep{chat.ProjectStartUnconfirmed, chat.ProjectStarted, chat.ProjectHeartbeat, chat.ProjectEnded, chat.ProjectUnconfirmed} {
		a.checkProject(event)
	}
	a.Events.Publish(chat.Event{Platform: "bilibili", AuthorName: "private-alias", Text: "private-message"})
	a.Check.Record("twitch", livecheck.OfficialEvent)
	view := a.Check.Snapshot()
	if view.Project.StartUnconfirmed != 1 || view.Project.Heartbeats != 1 || view.Project.Starts != 1 || view.Project.EndConfirmed != 1 || view.Project.EndUnconfirmed != 1 || view.Channels["bilibili"].OfficialEvents != 0 {
		t.Fatal("unconfirmed cleanup or preview counted as live")
	}
	b, err := json.Marshal(view)
	if err != nil || strings.Contains(string(b), "private-") || strings.Contains(string(b), "44556324") {
		t.Fatal("private data entered report")
	}
}

func TestOrdinarySessionDoesNotCollectCheckEvidence(t *testing.T) {
	a, _ := setupApp(t, "youtube", nil)
	if a.Check != nil || a.Form().SessionOnly {
		t.Fatal("enabled without an explicit isolated instance")
	}
}
