package extra

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	ac "github.com/orzogc/acfundanmu"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// The guest SDK initializes synchronously without a context and can log raw
// server responses. Run it in a cancellable copy of this executable with no
// console output, no account parameters and only a typed event pipe.
func AcFun(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(child, exe, "-acfun-chat", c.Room)
	hideWorker(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	timer := time.AfterFunc(25*time.Second, cancel)
	defer timer.Stop()
	scanner := bufio.NewScanner(out)
	scanner.Buffer(nil, 256<<10)
	connected := false
	for scanner.Scan() {
		var e chat.Event
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.RoomID != c.Room {
			cancel()
			break
		}
		if !connected {
			timer.Stop()
			connected = true
			report("CONNECTED", "")
		}
		if e.Kind != "" {
			emit(e)
		}
	}
	if scanner.Err() != nil {
		cancel()
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !connected {
		return fmt.Errorf("无法获取 AcFun 公开弹幕，请确认主播正在直播并检查网络：%w", chat.ErrAction)
	}
	if err != nil {
		return errors.New("AcFun 弹幕连接中断")
	}
	return chat.ErrEnded
}

func acEvent(room string, m ac.DanmuMessage) chat.Event {
	e := chat.Event{RoomID: room}
	if t := m.GetSendTime(); t > 0 {
		e.PublishedAt = time.UnixMilli(t).UTC()
	}
	if u := m.GetUserInfo(); u != nil {
		e.AuthorName = u.Nickname
		e.AuthorID = strconv.FormatInt(u.UserID, 10)
		if u.Medal.ClubName != "" {
			e.Badges = fmt.Sprintf("%s %d", u.Medal.ClubName, u.Medal.Level)
		}
	}
	switch v := m.(type) {
	case *ac.Comment:
		e.Kind, e.Text = "text", v.Content
		if v.SendTime > 0 {
			e.EventID = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s", e.AuthorID, v.SendTime, v.Content))))
		}
	case *ac.Gift:
		e.Kind, e.Text = "gift", "送出 "+v.GiftName
		e.SourceUnits = fmt.Sprintf("× %d", int64(v.Count)*int64(max(1, v.Combo)))
		if v.PayWalletType == 1 && v.Value > 0 {
			e.Amount = &chat.Money{Decimal: fmt.Sprintf("%d.%03d", v.Value/1000, v.Value%1000), Currency: "AC 币"}
		}
	case *ac.JoinClub:
		e.Kind, e.Text = "membership", "加入守护团"
	case *ac.FollowAuthor:
		e.Kind, e.Text = "follow", "关注了主播"
	case *ac.RichText:
		var b strings.Builder
		for _, part := range v.Segments {
			switch p := part.(type) {
			case *ac.RichTextUserInfo:
				b.WriteString(p.Nickname)
			case *ac.RichTextPlain:
				b.WriteString(p.Text)
			case *ac.RichTextImage:
				b.WriteString(p.AlternativeText)
			}
		}
		e.Kind, e.Text = "text", b.String()
	}
	return e
}

// AcFunWorker runs only in the isolated guest subprocess. EOF on stdin means
// the parent exited unexpectedly, including while the SDK was initializing.
func AcFunWorker(room string) int {
	log.SetOutput(io.Discard)
	uid, err := strconv.ParseInt(room, 10, 64)
	if err != nil || uid <= 0 {
		return 1
	}
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); os.Exit(0) }()
	live, err := ac.NewAcFunLive(ac.SetLiverUID(uid))
	if err != nil {
		return 1
	}
	enc := json.NewEncoder(os.Stdout)
	var mu sync.Mutex
	send := func(m ac.DanmuMessage) {
		mu.Lock()
		defer mu.Unlock()
		if enc.Encode(acEvent(room, m)) != nil {
			os.Exit(1)
		}
	}
	var ready sync.Once
	announce := func() {
		ready.Do(func() {
			mu.Lock()
			defer mu.Unlock()
			_ = enc.Encode(chat.Event{RoomID: room})
		})
	}
	live.OnDisplayInfo(func(*ac.AcFunLive, *ac.DisplayInfo) { announce() })
	live.OnRecentComment(func(_ *ac.AcFunLive, items []ac.Comment) {
		announce()
		for i := range items {
			send(&items[i])
		}
	})
	live.OnComment(func(_ *ac.AcFunLive, v *ac.Comment) { send(v) })
	live.OnGift(func(_ *ac.AcFunLive, v *ac.Gift) { send(v) })
	live.OnJoinClub(func(_ *ac.AcFunLive, v *ac.JoinClub) { send(v) })
	live.OnRichText(func(_ *ac.AcFunLive, v *ac.RichText) { send(v) })
	live.OnFollowAuthor(func(_ *ac.AcFunLive, v *ac.FollowAuthor) { send(v) })
	if err := <-live.StartDanmu(context.Background(), true); err != nil {
		return 1
	}
	return 0
}
