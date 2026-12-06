package media

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"math"
	"net"
	"reflect"
	"strings"
	"time"

	mp4 "github.com/abema/go-mp4"
	rtmp "github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/amf0"
	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortmplib/pkg/message"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
)

var errFormat = errors.New("请在 OBS 选择单路 H.264 (AVC) 视频和单路 AAC-LC 音频")

func unsupportedVideo(codec message.FourCC) error {
	switch codec {
	case message.FourCCHEVC:
		return errors.New("检测到 Enhanced RTMP HEVC (H.265)，请在 OBS 输出设置选择 H.264 (AVC) 后重新推流")
	case message.FourCCAV1:
		return errors.New("检测到 Enhanced RTMP AV1，请在 OBS 输出设置选择 H.264 (AVC) 后重新推流")
	default:
		return errFormat
	}
}

var errMedia = errors.New("OBS 编码数据或时间戳无效，请检查编码器后重新推流")

type streamFormat struct {
	video    *codecs.H264
	audio    *mpeg4audio.AudioSpecificConfig
	metadata amf0.Object
}

type packet struct {
	received    time.Time
	video       [][]byte
	audio       []byte
	dts, offset time.Duration
	key         bool
	size        int
}

func (e *Engine) accept(s *session) {
	slots := make(chan struct{}, 8)
	for {
		c, err := s.listener.Accept()
		if err != nil {
			return
		}
		select {
		case slots <- struct{}{}:
			s.wg.Go(func() { defer func() { <-slots }(); e.ingest(s, c) })
		default:
			c.Close()
		}
	}
}

func (e *Engine) ingest(s *session, c net.Conn) {
	defer c.Close()
	stop := context.AfterFunc(s.ctx, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(8 * time.Second))
	conn := &rtmp.ServerConn{RW: c}
	if conn.Initialize() != nil || conn.AcceptConn() != nil {
		return
	}
	u := conn.URL
	if !conn.Publish || u == nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || subtle.ConstantTimeCompare([]byte(u.EscapedPath()), []byte("/live/"+s.key)) != 1 {
		_ = conn.RejectAction()
		return
	}
	e.mu.Lock()
	if e.session != s || s.claimed {
		e.mu.Unlock()
		_ = conn.RejectAction()
		return
	}
	s.claimed = true
	e.inputError = ""
	e.mu.Unlock()
	var problem string
	defer func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		s.claimed = false
		if e.session != s {
			return
		}
		e.input = "WAITING_FOR_INPUT"
		e.inputError = problem
		e.format = nil
		for _, t := range e.targets {
			e.resetTarget(t)
		}
	}()
	if conn.AcceptAction() != nil {
		return
	}
	d := decoder{}
	probeEnd := time.Now().Add(8 * time.Second)
	for {
		deadline := time.Now().Add(10 * time.Second)
		if !d.ready() {
			deadline = probeEnd
			if time.Now().After(probeEnd) {
				problem = errFormat.Error()
				return
			}
		}
		_ = c.SetDeadline(deadline)
		msg, err := conn.Read()
		if err != nil {
			if !d.ready() || (!errors.Is(err, io.EOF) && !isNetworkError(err)) {
				problem = errFormat.Error()
			}
			return
		}
		p, changed, err := d.decode(msg)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				problem = err.Error()
			} else {
				// Publishers often send deleteStream after the sequence-end marker.
				// A bounded drain avoids resetting a socket with unread final commands.
				c.SetDeadline(time.Now().Add(250 * time.Millisecond))
				for {
					if _, err := conn.Read(); err != nil {
						break
					}
				}
			}
			return
		}
		if !d.ready() {
			continue
		}
		var reset bool
		if p != nil {
			p.dts, reset = d.clock.unwrap(p.dts, p.video != nil)
			changed = changed || reset
		}
		if changed {
			f := d.format
			e.updateFormat(s, &f, reset)
		}
		if p != nil {
			e.distribute(s, *p)
		}
	}
}

func isNetworkError(err error) bool { var op *net.OpError; return errors.As(err, &op) }

// Different RTMP chunk streams share one clock. Map each uint32 timestamp into
// the epoch nearest the last observed timestamp, allowing A/V interleaving across a wrap.
type timeline struct {
	set    bool
	anchor int64
	last   [2]int64
	seen   [2]bool
}

func (t *timeline) unwrap(d time.Duration, video bool) (time.Duration, bool) {
	const epoch int64 = 1 << 32
	n := int64(uint32(d / time.Millisecond))
	if t.set {
		n += t.anchor &^ (epoch - 1)
		if n-t.anchor > epoch/2 {
			n -= epoch
		} else if t.anchor-n > epoch/2 {
			n += epoch
		}
	}
	i := 0
	if video {
		i = 1
	}
	reset := t.seen[i] && (n < t.last[i] || n-t.last[i] > 30_000)
	if reset {
		t.seen = [2]bool{}
	}
	t.last[i] = n
	t.seen[i] = true
	t.anchor = n
	t.set = true
	return time.Duration(n) * time.Millisecond, reset
}

type decoder struct {
	format      streamFormat
	clock       timeline
	lengthBytes int
}

func (d *decoder) ready() bool { return d.format.video != nil && d.format.audio != nil }

func (d *decoder) videoConfig(c *mp4.AVCDecoderConfiguration) (*packet, bool, error) {
	if c == nil || len(c.SequenceParameterSets) != 1 || len(c.PictureParameterSets) != 1 {
		return nil, false, errFormat
	}
	d.lengthBytes = int(c.LengthSizeMinusOne) + 1
	return d.videoParams(c.SequenceParameterSets[0].NALUnit, c.PictureParameterSets[0].NALUnit)
}

func (d *decoder) videoParams(sps, pps []byte) (*packet, bool, error) {
	v := d.format.video
	if v != nil && bytes.Equal(v.SPS, sps) && bytes.Equal(v.PPS, pps) {
		return nil, false, nil
	}
	if len(sps) < 4 || len(pps) < 1 || sps[0]&31 != 7 || pps[0]&31 != 8 {
		return nil, false, errMedia
	}
	var parsed h264.SPS
	if parsed.Unmarshal(sps) != nil {
		return nil, false, errMedia
	}
	d.format.video = &codecs.H264{SPS: bytes.Clone(sps), PPS: bytes.Clone(pps)}
	return nil, true, nil
}

func (d *decoder) audioConfig(c *mpeg4audio.AudioSpecificConfig) (*packet, bool, error) {
	if c == nil || c.Type != mpeg4audio.ObjectTypeAACLC || c.ExtensionType != 0 {
		return nil, false, errFormat
	}
	if d.format.audio != nil && *d.format.audio == *c {
		return nil, false, nil
	}
	cfg := *c
	d.format.audio = &cfg
	return nil, true, nil
}

func (d *decoder) videoAU(data []byte, dts, offset time.Duration) (*packet, bool, error) {
	if d.format.video == nil {
		return nil, false, errFormat
	}
	if len(data) == 0 || len(data) > 8<<20 {
		return nil, false, errMedia
	}
	// All asynchronous consumers share one immutable payload allocation.
	buf := bytes.Clone(data)
	var au h264.AVCC
	if d.lengthBytes == 4 {
		if err := au.Unmarshal(buf); err != nil {
			return nil, false, errMedia
		}
	} else {
		width := d.lengthBytes
		if width < 1 || width > 3 {
			return nil, false, errMedia
		}
		for len(buf) > 0 {
			if len(buf) < width || len(au) >= h264.MaxNALUsPerAccessUnit {
				return nil, false, errMedia
			}
			n := 0
			for _, b := range buf[:width] {
				n = n<<8 | int(b)
			}
			buf = buf[width:]
			if n == 0 || n > len(buf) {
				return nil, false, errMedia
			}
			au = append(au, buf[:n])
			buf = buf[n:]
		}
	}
	sps, pps := d.format.video.SPS, d.format.video.PPS
	for _, nalu := range au {
		switch nalu[0] & 31 {
		case 7:
			sps = nalu
		case 8:
			pps = nalu
		}
	}
	_, changed, err := d.videoParams(sps, pps)
	if err != nil {
		return nil, false, err
	}
	return &packet{video: au, dts: dts, offset: offset, size: len(data), key: h264.IsRandomAccess(au)}, changed, nil
}

func (d *decoder) audioAU(data []byte, dts time.Duration) (*packet, bool, error) {
	if d.format.audio == nil {
		return nil, false, errFormat
	}
	if len(data) == 0 || len(data) > 8<<20 {
		return nil, false, errMedia
	}
	return &packet{audio: bytes.Clone(data), size: len(data), dts: dts}, false, nil
}

func (d *decoder) decode(msg message.Message) (*packet, bool, error) {
	switch m := msg.(type) {
	case *message.Video:
		if m.FrameType == message.VideoFrameTypeCommand {
			break
		}
		if m.Codec != message.CodecH264 {
			return nil, false, errFormat
		}
		switch m.PacketType {
		case message.VideoPacketTypeConfig:
			return d.videoConfig(m.AVCConfig)
		case message.VideoPacketTypeAU:
			return d.videoAU(m.AU, m.DTS, m.PTSDelta)
		case message.VideoPacketTypeEOS:
			return nil, false, io.EOF
		}
	case *message.Audio:
		if m.Codec == 0 {
			break
		}
		if m.Codec != message.CodecMPEG4Audio {
			return nil, false, errFormat
		}
		if m.AACType == message.AudioAACTypeConfig {
			return d.audioConfig(m.AACConfig)
		}
		return d.audioAU(m.AU, m.DTS)
	case *message.AudioExMultitrack:
		if m.TrackID != 0 {
			return nil, false, errFormat
		}
		return d.decode(m.Wrapped)
	case *message.VideoExMultitrack:
		if m.TrackID != 0 {
			return nil, false, errFormat
		}
		return d.decode(m.Wrapped)
	case *message.VideoExSequenceStart:
		if m.FourCC != message.FourCCAVC {
			return nil, false, unsupportedVideo(m.FourCC)
		}
		return d.videoConfig(m.AVCConfig)
	case *message.VideoExCodedFrames:
		if m.FourCC != message.FourCCAVC {
			return nil, false, unsupportedVideo(m.FourCC)
		}
		return d.videoAU(m.Payload, m.DTS, m.PTSDelta)
	case *message.VideoExFramesX:
		if m.FourCC != message.FourCCAVC {
			return nil, false, unsupportedVideo(m.FourCC)
		}
		return d.videoAU(m.Payload, m.DTS, 0)
	case *message.AudioExSequenceStart:
		if m.FourCC != message.FourCCMP4A {
			return nil, false, errFormat
		}
		return d.audioConfig(m.AACConfig)
	case *message.AudioExCodedFrames:
		if m.FourCC != message.FourCCMP4A {
			return nil, false, errFormat
		}
		return d.audioAU(m.Payload, m.DTS)
	case *message.AudioExSequenceEnd, *message.VideoExSequenceEnd:
		return nil, false, io.EOF
	case *message.DataAMF0:
		meta := numericMetadata(m.Payload)
		if len(meta) > 0 && !reflect.DeepEqual(d.format.metadata, meta) {
			d.format.metadata = meta
			return nil, true, nil
		}
	case *message.CommandAMF0:
		if m.Name == "deleteStream" || m.Name == "closeStream" {
			return nil, false, io.EOF
		}
	}
	return nil, false, nil
}

// Forward encoder geometry, rate and codec IDs; omit arbitrary AMF strings and objects.
func numericMetadata(data amf0.Data) amf0.Object {
	if len(data) == 3 && data[0] == "@setDataFrame" {
		data = data[1:]
	}
	if len(data) != 2 || data[0] != "onMetaData" {
		return nil
	}
	var obj amf0.Object
	switch v := data[1].(type) {
	case amf0.Object:
		obj = v
	case amf0.ECMAArray:
		obj = amf0.Object(v)
	default:
		return nil
	}
	var out amf0.Object
	for _, k := range strings.Fields("width height framerate videocodecid audiocodecid videodatarate audiodatarate audiosamplerate audiosamplesize audiochannels") {
		if val, ok := obj.Get(k); ok {
			if n, ok := val.(float64); ok && n >= 0 && !math.IsInf(n, 0) {
				out = append(out, amf0.ObjectEntry{Key: k, Value: n})
			}
		}
	}
	return out
}
