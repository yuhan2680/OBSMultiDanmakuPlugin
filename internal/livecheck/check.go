// Package livecheck records a bounded, strictly typed set of local observations
// for an explicitly requested test session. It has no network client, chat
// buffer, account, credential or free-text field.
package livecheck

import (
	"maps"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const Schema = "multistream.live-check/v1"

var platforms = [...]string{"youtube", "bilibili", "twitch"}

// Sample contains only the counters needed by the recorder. A connection
// qualifies for chat timing only on the authenticated official transport.
type Sample struct {
	Generation                 uint64
	Publishing, AuthorizedChat bool
	BytesSent                  uint64
	VideoFrames, AudioPackets  uint64
	Retries, Resets            int
	LatencyP95MS               int64
}

type Span struct {
	Active    bool  `json:"active"`
	TotalMS   int64 `json:"totalMs"`
	LongestMS int64 `json:"longestMs"`
	CurrentMS int64 `json:"currentMs"`
}

// Count only intervals bounded by two positive observations. Suspend,
// reconnect and long scheduler gaps are never added to a continuous run.
func (s *Span) observe(on bool, interval time.Duration, continuous bool) {
	if on && s.Active && continuous {
		s.CurrentMS += interval.Milliseconds()
		s.TotalMS += interval.Milliseconds()
		s.LongestMS = max(s.LongestMS, s.CurrentMS)
	} else {
		s.CurrentMS = 0
	}
	s.Active = on
}

type Channel struct {
	Media          Span     `json:"media"`
	AV             Span     `json:"audioVideo"`
	VideoProgress  bool     `json:"videoProgress"`
	AudioProgress  bool     `json:"audioProgress"`
	VideoFrames    uint64   `json:"videoFrames"`
	AudioPackets   uint64   `json:"audioPackets"`
	Recovery       Recovery `json:"isolatedRecovery"`
	Chat           Span     `json:"officialChat"`
	WrittenBytes   uint64   `json:"writtenBytes"`
	PeakP95MS      int64    `json:"peakP95Ms"`
	Reconnects     int      `json:"retries"`
	QueueResets    int      `json:"queueResets"`
	Resumptions    int      `json:"resumptions"`
	OfficialEvents uint64   `json:"officialEvents"`
	Grants         int      `json:"oauthGrants"`
	Renewals       int      `json:"oauthRenewals"`
	Rotations      int      `json:"refreshTokenRotations"`
	FailedRenewals int      `json:"failedRenewals"`
	IngestReads    int      `json:"ingestReads"`
	Revocations    int      `json:"confirmedRevocations"`
}

type Project struct {
	Starts           int `json:"starts"`
	StartUnconfirmed int `json:"startUnconfirmed"`
	Heartbeats       int `json:"heartbeats"`
	EndConfirmed     int `json:"endConfirmed"`
	EndUnconfirmed   int `json:"endUnconfirmed"`
}

type Exit struct {
	Requested        bool  `json:"requested"`
	ControllerClosed bool  `json:"controllerClosed"`
	ProcessMS        int64 `json:"processMs"`
	CleanExit        bool  `json:"cleanExit"`
	UIReleased       bool  `json:"uiPortReleased"`
	MediaPorts       int   `json:"mediaPortsChecked"`
	MediaReleased    int   `json:"mediaPortsReleased"`
	CallbackPorts    int   `json:"callbackPortsChecked"`
	CallbackReleased int   `json:"callbackPortsReleased"`
	RemovedProfile   bool  `json:"removedTemporaryProfile"`
	WithinBudget     bool  `json:"withinLocalBudget"`
}

type Report struct {
	Schema    string             `json:"schema"`
	OS        string             `json:"os"`
	Arch      string             `json:"arch"`
	Revision  string             `json:"revision,omitempty"`
	Started   time.Time          `json:"startedUtc"`
	ElapsedMS int64              `json:"elapsedMs"`
	Samples   uint64             `json:"samples"`
	Gaps      int                `json:"sampleGaps"`
	Channels  map[string]Channel `json:"channels"`
	Media     Span               `json:"threeOutputs"`
	AV        Span               `json:"threeAudioVideo"`
	AVChat    Span               `json:"audioVideoAndChats"`
	Chat      Span               `json:"threeOfficialChats"`
	Combined  Span               `json:"outputsAndChats"`
	Project   Project            `json:"bilibiliProject"`
	Manual    map[string]bool    `json:"operatorChecks"`
	Exit      *Exit              `json:"exit,omitempty"`
}

type Tracker struct {
	mu          sync.Mutex
	r           Report
	start, last time.Time
	prev        map[string]Sample
	hadOutput   map[string]bool
	interrupted map[string]bool
	trial       recoveryTrial
	ports       map[int]bool
	callbacks   map[int]bool
}

func New(now time.Time) *Tracker {
	r := Report{Schema: Schema, OS: runtime.GOOS, Arch: runtime.GOARCH, Started: now.UTC(), Channels: map[string]Channel{}, Manual: map[string]bool{}}
	for _, id := range platforms {
		r.Channels[id] = Channel{}
		for _, key := range []string{"video", "audio", "sync", "chat"} {
			r.Manual[id+"."+key] = false
		}
	}
	for _, key := range []string{"visibility", "bilibiliApproval", "independentRecovery", "sourceLabels", "revocationChecked"} {
		r.Manual[key] = false
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, kv := range info.Settings {
			if kv.Key == "vcs.revision" && len(kv.Value) == 40 && strings.Trim(kv.Value, "0123456789abcdef") == "" {
				r.Revision = kv.Value
			}
		}
	}
	return &Tracker{r: r, start: now, prev: map[string]Sample{}, hadOutput: map[string]bool{}, interrupted: map[string]bool{}, ports: map[int]bool{}}
}

func (c *Tracker) Snapshot() Report {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.r
	r.Channels = maps.Clone(r.Channels)
	r.Manual = maps.Clone(r.Manual)
	return r
}

func (c *Tracker) Mark(key string, value bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, known := c.r.Manual[key]; !known {
		return false
	}
	c.r.Manual[key] = value
	return true
}

func (c *Tracker) Listen(port int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if port > 0 && port <= 65535 {
		c.ports[port] = true
	}
}

// Ports is for the local supervisor only. Port numbers are never exported.
func (c *Tracker) Ports() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	var ports []int
	for n := range c.ports {
		ports = append(ports, n)
	}
	return ports
}

// ListenCallback and CallbackPorts never expose loopback port numbers
// in a report. The separate supervisor checks them after process exit.
func (c *Tracker) ListenCallback(port int) {
	if port <= 0 || port > 65535 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.callbacks == nil {
		c.callbacks = map[int]bool{}
	}
	c.callbacks[port] = true
}

func (c *Tracker) CallbackPorts() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	ports := make([]int, 0, len(c.callbacks))
	for port := range c.callbacks {
		ports = append(ports, port)
	}
	return ports
}

type Action uint8

const (
	OfficialEvent Action = iota
	ChatInterrupted
	Grant
	RenewalSaved
	RenewalRotated
	RenewalFailed
	Ingest
	Revoke
	ProjectStart
	ProjectStartFailed
	ProjectHeartbeat
	ProjectEnd
	ProjectEndFailed
)

func (c *Tracker) Record(id string, what Action) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.r.Channels[id]
	if !ok {
		return
	}
	switch what {
	case OfficialEvent:
		ch.OfficialEvents++
	case Grant:
		ch.Grants++
	case RenewalSaved, RenewalRotated, RenewalFailed:
		if id != "youtube" && id != "twitch" {
			return
		}
		if what == RenewalFailed {
			ch.FailedRenewals++
		} else {
			ch.Renewals++
			if what == RenewalRotated {
				ch.Rotations++
			}
		}
	case Ingest:
		ch.IngestReads++
	case Revoke:
		ch.Revocations++
	case ChatInterrupted:
		c.interrupted[id] = true
	default:
		if id != "bilibili" {
			return
		}
		switch what {
		case ProjectStart:
			c.r.Project.Starts++
		case ProjectStartFailed:
			c.r.Project.StartUnconfirmed++
		case ProjectHeartbeat:
			c.r.Project.Heartbeats++
		case ProjectEnd:
			c.r.Project.EndConfirmed++
		case ProjectEndFailed:
			c.r.Project.EndUnconfirmed++
		}
	}
	c.r.Channels[id] = ch
}

// Counters restart when the user disables then enables a target.
func delta[T int | uint64](a, b T) T {
	if b < a {
		return b
	}
	return b - a
}

func (c *Tracker) Observe(now time.Time, input map[string]Sample) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now.Before(c.start) || !now.After(c.last) {
		return
	}
	dt := now.Sub(c.last)
	continuous := !c.last.IsZero() && dt <= 2500*time.Millisecond
	if !continuous && !c.last.IsZero() {
		c.r.Gaps++
	}
	previousMS := c.r.ElapsedMS
	c.r.ElapsedMS = now.Sub(c.start).Milliseconds()
	c.r.Samples++
	allMedia, allChat, mediaContinuous, chatContinuous := true, true, continuous, continuous
	allAV, avContinuous := true, continuous
	var progress [len(platforms)]trackProgress
	for i, id := range platforms {
		s, p := input[id], c.prev[id]
		replaced := p.Generation != s.Generation
		reconfigured := replaced && p.Generation > 0 && s.Generation > 0
		if replaced {
			p = Sample{}
		}
		ch := c.r.Channels[id]
		written := delta(p.BytesSent, s.BytesSent)
		ch.WrittenBytes += written
		ch.Reconnects += delta(p.Retries, s.Retries)
		ch.QueueResets += delta(p.Resets, s.Resets)
		ch.PeakP95MS = max(ch.PeakP95MS, s.LatencyP95MS)
		// A socket with no writes is not evidence of ongoing delivery.
		active := s.Publishing && written > 0
		sameOutput := continuous && !replaced && s.BytesSent >= p.BytesSent && p.Retries == s.Retries && p.Resets == s.Resets
		video, audio := delta(p.VideoFrames, s.VideoFrames), delta(p.AudioPackets, s.AudioPackets)
		ch.VideoFrames += video
		ch.AudioPackets += audio
		ch.VideoProgress = active && video > 0
		ch.AudioProgress = active && audio > 0
		av := ch.VideoProgress && ch.AudioProgress
		sameTracks := sameOutput && s.VideoFrames >= p.VideoFrames && s.AudioPackets >= p.AudioPackets
		progress[i] = trackProgress{steady: av && ch.AV.Active && sameTracks, retry: !replaced && s.Retries > p.Retries, reconfigured: reconfigured}
		ch.AV.observe(av, dt, sameTracks)
		allAV = allAV && av
		avContinuous = avContinuous && sameTracks
		sameChat := continuous && !c.interrupted[id]
		if active && c.hadOutput[id] && (!ch.Media.Active || (continuous && !sameOutput)) {
			ch.Resumptions++
		}
		c.hadOutput[id] = c.hadOutput[id] || active
		ch.Media.observe(active, dt, sameOutput)
		ch.Chat.observe(s.AuthorizedChat, dt, sameChat)
		allMedia, allChat = allMedia && active, allChat && s.AuthorizedChat
		mediaContinuous, chatContinuous = mediaContinuous && sameOutput, chatContinuous && sameChat
		c.r.Channels[id] = ch
		c.prev[id] = s
	}
	c.recordRecovery(progress, previousMS, continuous)
	c.r.AV.observe(allAV, dt, avContinuous)
	c.r.AVChat.observe(allAV && allChat, dt, avContinuous && chatContinuous)
	c.r.Media.observe(allMedia, dt, mediaContinuous)
	c.r.Chat.observe(allChat, dt, chatContinuous)
	c.r.Combined.observe(allMedia && allChat, dt, mediaContinuous && chatContinuous)
	clear(c.interrupted)
	c.last = now
}
