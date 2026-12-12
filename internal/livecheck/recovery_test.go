package livecheck

import (
	"testing"
	"time"
)

type trialFixture struct {
	*Tracker
	now  time.Time
	data map[string]Sample
}

func newTrialFixture() *trialFixture {
	base := time.Unix(1000, 0)
	f := &trialFixture{New(base), base, map[string]Sample{}}
	for _, id := range platforms {
		f.data[id] = Sample{Generation: 1, Publishing: true, AuthorizedChat: true}
	}
	f.advance(nil)
	f.advance(nil)
	return f
}

func (f *trialFixture) advance(edit func(string, *Sample)) {
	for id, s := range f.data {
		s.BytesSent += 200
		s.VideoFrames += 30
		s.AudioPackets += 47
		if edit != nil {
			edit(id, &s)
		}
		f.data[id] = s
	}
	f.now = f.now.Add(time.Second)
	f.Observe(f.now, f.data)
}

func TestCheckRequiresBothTracks(t *testing.T) {
	f := newTrialFixture()
	f.advance(func(id string, s *Sample) {
		if id == "youtube" {
			s.VideoFrames -= 30
		}
		if id == "twitch" {
			s.AudioPackets -= 47
		}
	})
	r := f.Snapshot()
	yt, tw := r.Channels["youtube"], r.Channels["twitch"]
	if !r.Media.Active || !r.Combined.Active || r.AV.Active || r.AVChat.Active || r.AV.TotalMS != 1000 || yt.VideoProgress || !yt.AudioProgress || tw.AudioProgress || !tw.VideoProgress {
		t.Fatal("single track writes miscounted", r)
	}
	f.advance(nil)
	f.Record("twitch", ChatInterrupted)
	f.advance(nil)
	r = f.Snapshot()
	if r.AV.CurrentMS != 1000 || r.AVChat.CurrentMS != 0 || r.Media.TotalMS != 4000 || r.AV.TotalMS != 2000 || r.Channels["twitch"].AudioPackets != 188 || r.Channels["youtube"].VideoFrames != 120 {
		t.Fatal("track counters or chat continuity", r)
	}
}

func TestIsolatedRecoveryRequiresContinuousPeers(t *testing.T) {
	for _, scenario := range []string{"retry", "replacement", "fast", "fast replacement", "other retry", "other reset", "other audio", "overlap", "sampling gap", "no retry", "all restart", "startup", "not stable", "newly active"} {
		t.Run(scenario, func(t *testing.T) {
			f := newTrialFixture()
			if scenario == "startup" {
				f.Tracker = New(f.now)
			}
			if scenario == "not stable" {
				f.advance(func(id string, s *Sample) {
					if id == "youtube" {
						s.AudioPackets -= 47
					}
				})
				f.advance(nil)
			}
			f.advance(func(id string, s *Sample) {
				if scenario == "all restart" {
					s.Generation++
				}
				if id != "bilibili" {
					return
				}
				switch scenario {
				case "replacement", "fast replacement":
					s.Generation++
					s.BytesSent = 5
					s.AudioPackets = 1
					s.VideoFrames = 1
				case "no retry":
					s.VideoFrames -= 30
				default:
					s.Retries++
				}
				s.Publishing = scenario == "fast" || scenario == "fast replacement"
			})
			if scenario == "sampling gap" {
				f.now = f.now.Add(3 * time.Second)
			}
			f.advance(func(id string, s *Sample) {
				if id == "bilibili" {
					s.Publishing = true
					if scenario == "replacement" {
						s.Generation++
						s.VideoFrames = 1
						s.AudioPackets = 2
						s.BytesSent = 9
					}
				}
				if id == "twitch" {
					switch scenario {
					case "other retry":
						s.Retries++
					case "other reset":
						s.Resets++
					case "other audio":
						s.AudioPackets -= 47
					case "overlap":
						s.Publishing = false
					}
				}
			})
			if scenario != "newly active" {
				f.advance(nil)
				f.advance(nil)
			}
			r := f.Snapshot()
			want := Recovery{}
			switch scenario {
			case "fast":
				want = Recovery{Automatic: 1, LastWindowMS: 2000}
			case "retry":
				want = Recovery{Automatic: 1, LastWindowMS: 3000}
			case "fast replacement":
				want = Recovery{Reconfigured: 1, LastWindowMS: 2000}
			case "replacement":
				want = Recovery{Reconfigured: 1, LastWindowMS: 3000}
			}
			if got := r.Channels["bilibili"].Recovery; got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			for _, id := range []string{"twitch", "youtube"} {
				if r.Channels[id].Recovery != (Recovery{}) {
					t.Fatal("counted a peer")
				}
			}
		})
	}
}
