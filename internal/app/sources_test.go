package app

import (
	"context"
	"errors"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestBilibiliOfficialAutoModeUsesOnlyItsAuthorizedProject(t *testing.T) {
	official, ok := sourceFor(config.Target{ID: "bilibili", Mode: "official"})
	if !ok || official.live != nil {
		t.Fatal("official mode must use project lifecycle events without polling the Web API")
	}
	var called bool
	official.run = func(context.Context, chat.Config, func(chat.Event), func(string, string)) error {
		called = true
		return chat.ErrEnded
	}
	if err := official.runWhileLive(t.Context(), chat.Config{}, nil, nil); !called || !errors.Is(err, chat.ErrEnded) {
		t.Fatal("official project did not control lifecycle", err)
	}
	web, ok := sourceFor(config.Target{ID: "bilibili", Mode: "web"})
	if !ok || web.live == nil {
		t.Fatal("missing authorized Web monitor")
	}
	if _, err := web.live(t.Context(), chat.Config{}); !errors.Is(err, chat.ErrAction) {
		t.Fatal("Web status read without service permission", err)
	}
}
