package livecheck

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDurationsRequireIndependentProgressAndRejectSamplingGaps(t *testing.T) {
	base := time.Unix(1000, 0)
	c := New(base)
	input := map[string]Sample{}
	for _, p := range platforms {
		input[p] = Sample{Publishing: true, AuthorizedChat: true}
	}
	observe := func(n int, stall string) {
		for id, s := range input {
			if id != stall {
				s.BytesSent += 100
			}
			input[id] = s
		}
		c.Observe(base.Add(time.Duration(n)*time.Second), input)
	}
	observe(1, "")
	observe(2, "")
	observe(3, "")
	if s := c.Snapshot(); s.Media.LongestMS != 2000 || s.Chat.LongestMS != 2000 || s.Combined.LongestMS != 2000 {
		t.Fatal(s)
	}
	observe(4, "youtube")
	stall := c.Snapshot()
	if stall.Media.Active || !stall.Chat.Active || stall.Channels["youtube"].Media.Active || stall.Channels["twitch"].Media.TotalMS != 3000 {
		t.Fatal(stall)
	}
	observe(5, "")
	observe(6, "")
	c.Record("twitch", ChatInterrupted)
	observe(7, "")
	s := c.Snapshot()
	if s.Media.TotalMS != 4000 || s.Chat.TotalMS != 5000 || s.Combined.TotalMS != 3000 || s.Chat.LongestMS != 5000 || s.Channels["youtube"].Resumptions != 1 {
		t.Fatal(s)
	}
	// A retry inside a polling interval must break the old continuous span.
	v := input["bilibili"]
	v.Retries++
	v.Resets++
	v.LatencyP95MS = 50
	input["bilibili"] = v
	observe(8, "")
	s = c.Snapshot()
	if s.Media.CurrentMS != 0 || s.Chat.CurrentMS != 1000 || s.Channels["bilibili"].Reconnects != 1 || s.Channels["bilibili"].QueueResets != 1 {
		t.Fatal(s)
	}
	observe(800, "")
	observe(801, "")
	s = c.Snapshot()
	if s.Gaps != 1 || s.Combined.CurrentMS != 1000 || s.Media.TotalMS != 5000 || s.Channels["bilibili"].PeakP95MS != 50 {
		t.Fatal(s)
	}
	// Dropping the target resets only its counters. A disconnected chat
	// does not suppress every other channel's accumulated media duration.
	input["twitch"] = Sample{}
	observe(802, "twitch")
	input["twitch"] = Sample{Publishing: true, BytesSent: 2}
	observe(803, "twitch")
	s = c.Snapshot()
	if s.Chat.Active || s.Combined.Active || !s.Media.Active || s.Channels["twitch"].WrittenBytes != 1002 {
		t.Fatal(s)
	}
	input["twitch"] = Sample{Generation: 1, Publishing: true, BytesSent: 500}
	observe(804, "twitch")
	s = c.Snapshot()
	if s.Channels["twitch"].WrittenBytes != 1502 || s.Channels["twitch"].Media.CurrentMS != 0 || s.Channels["twitch"].Resumptions != 2 {
		t.Fatal("rapid target replacement joined to previous broadcast")
	}
}

func TestPrivacyAndFixedFields(t *testing.T) {
	c := New(time.Now())
	c.Listen(22443)
	c.Listen(22443)
	c.Listen(-1)
	c.ListenCallback(33671)
	c.ListenCallback(33671)
	c.ListenCallback(0)
	c.ListenCallback(65536)
	if ports := c.CallbackPorts(); len(ports) != 1 || ports[0] != 33671 {
		t.Fatal("temporary port history")
	}
	c.CallbackPorts()[0] = 0
	if c.CallbackPorts()[0] != 33671 {
		t.Fatal("callback list mutated")
	}
	if len(c.Ports()) != 1 || c.Ports()[0] != 22443 {
		t.Fatal("port history")
	}
	if c.Mark("private-value", true) || !c.Mark("visibility", true) {
		t.Fatal("bad check whitelist")
	}
	c.Record("private-value", Grant)
	c.Record("twitch", ProjectHeartbeat)
	c.Observe(time.Now(), map[string]Sample{"private-value": {Publishing: true, AuthorizedChat: true}})
	copy := c.Snapshot()
	copy.Channels["private-value"] = Channel{}
	copy.Manual["private-value"] = true
	copy.Manual["visibility"] = false
	actual := c.Snapshot()
	raw, err := json.Marshal(actual)
	if err != nil || !actual.Manual["visibility"] || strings.Contains(string(raw), "private-value") || strings.Contains(string(raw), `"ports"`) || strings.Contains(string(raw), `"CallbackPorts"`) || strings.Contains(string(raw), `[33671]`) || len(actual.Manual) != 17 || len(actual.Channels) != 3 || actual.Project.Heartbeats != 0 {
		t.Fatal("report contained non-public metadata")
	}
}

func TestLifecycleAndConcurrentSnapshots(t *testing.T) {
	c := New(time.Now())
	var workers sync.WaitGroup
	for _, a := range []Action{OfficialEvent, ProjectStart, ProjectStartFailed, ProjectHeartbeat, ProjectEnd, ProjectEndFailed} {
		workers.Go(func() {
			for range 75 {
				c.Record("bilibili", a)
				_ = c.Snapshot()
			}
		})
	}
	for _, a := range []Action{Grant, Ingest, Revoke, RenewalSaved, RenewalRotated, RenewalFailed} {
		workers.Go(func() { c.Record("twitch", a); _ = c.Snapshot() })
	}
	workers.Wait()
	r := c.Snapshot()
	tw := r.Channels["twitch"]
	if r.Channels["bilibili"].OfficialEvents != 75 || r.Project != (Project{Starts: 75, Heartbeats: 75, EndConfirmed: 75, EndUnconfirmed: 75, StartUnconfirmed: 75}) || tw.Renewals != 2 || tw.Rotations != 1 || tw.FailedRenewals != 1 || r.Channels["bilibili"].Renewals != 0 || tw.Grants != 1 || tw.IngestReads != 1 || tw.Revocations != 1 {
		t.Fatal(r)
	}
}
