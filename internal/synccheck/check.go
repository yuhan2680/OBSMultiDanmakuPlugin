// Package synccheck measures the flash/tone offset in local recordings of
// docs/media/sync.mp4. It never decides whether a remote stream is working.
package synccheck

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	LimitMS     = 125
	scanSeconds = 30
	maxInput    = 512 << 20
	minPairs    = 4
)

var (
	errNativeFormat  = errors.New("请选用新版测试片的 MP4 录屏，其他格式请使用 -ffmpeg 模式")
	errFFmpegFormat  = errors.New("FFmpeg 模式支持 MP4、MOV、M4V、MKV、WebM 或 FLV 录像")
	errMFUnavailable = errors.New("Windows 媒体组件不可用，请安装媒体功能包或改用 -ffmpeg 模式")
	errFile          = errors.New("请选择本机普通录像文件，大小不超过 512 MiB")
	errPattern       = errors.New("没有识别出连续的新版测试片节奏，请检查卡顿、杂音或遮挡，重新录制 10 至 20 秒")
	errTime          = errors.New("解码时间戳不连续，请尝试用 FFmpeg 检查原始录像")
	errDuration      = errors.New("闪光或提示音长度异常，请检查画面遮挡、冻结和录屏音效")
	errCoverage      = errors.New("只有部分录屏包含测试信号，请检查是否中途断音或冻结")
	errVideo         = errors.New("可用闪光不足，请将新版测试片全屏居中播放，避免遮挡白色方块")
	errAudio         = errors.New("提示音不足，请检查录屏的第一条音轨是否录入播放器声音")
	errDecode        = errors.New("无法解码，请使用包含画面和声音的 H.264/AAC MP4 录像")
)

// Result uses audio minus video, so positive offsets indicate late sound.
type Result struct {
	Pairs        int     `json:"pairs"`
	MedianMS     float64 `json:"medianMs"`
	PeakMS       float64 `json:"peakMs"`
	WithinBudget bool    `json:"withinBudget"`
}

// Consistent checks the range of an imported sample against this detector.
// The stored peak is rounded to tenths, so 125.0 may represent a value
// slightly above the cutoff. Never override a negative decision at the edge.
func (r Result) Consistent() bool {
	return r.Pairs >= minPairs && r.Pairs <= scanSeconds+2 &&
		r.PeakMS >= math.Abs(r.MedianMS) && r.PeakMS <= float64(len(onset))*500 &&
		((r.WithinBudget && r.PeakMS <= LimitMS) || (!r.WithinBudget && r.PeakMS >= LimitMS))
}

func localPath(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) || strings.HasPrefix(name, "//") ||
		strings.HasPrefix(name, `\\`) || strings.Contains(name, "://") {
		return "", errFile
	}
	path, err := filepath.Abs(name)
	if err != nil || !localVolume(path) {
		return "", errFile
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil || !localVolume(path) {
		return "", errFile
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxInput {
		return "", errFile
	}
	return path, nil
}

func Analyze(ctx context.Context, name string, useFFmpeg bool) (Result, error) {
	path, err := localPath(name)
	if err != nil {
		return Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return Result{}, err
	}
	return analyzeTracks(ctx, path, useFFmpeg, &track{}, &track{})
}

func analyzeTracks(ctx context.Context, path string, useFFmpeg bool, v, a *track) (Result, error) {
	var err error
	if useFFmpeg {
		err = decodeFFmpeg(ctx, path, v, a)
	} else {
		err = decodeNative(ctx, path, v, a)
	}
	if err != nil {
		return Result{}, err
	}
	result, err := match(v.starts, a.starts)
	// A few matching pulses do not establish sync if the rest of a track
	// is silent, frozen or absent. Allow one clipped pulse at either edge.
	if result.WithinBudget && (!v.covered(result.Pairs) || !a.covered(result.Pairs)) {
		return Result{}, errCoverage
	}
	return result, err
}

// Convert both decoders' time-stamped observations into complete pulses.
// Discard partial pulses on either edge. Never synthesize missing timestamps.
type track struct {
	starts                    []float64
	first, last, rise         float64
	seen, high, completeStart bool
	shortTail                 bool
	fall                      float64
}

func (p *track) covered(pairs int) bool {
	return len(p.starts) >= minPairs && len(p.starts)-pairs <= 2 &&
		p.starts[0]-p.first <= 1.8 && p.last-p.starts[len(p.starts)-1] <= 1.8
}

func (p *track) observe(at float64, high bool) error {
	if math.IsNaN(at) || math.IsInf(at, 0) || math.Abs(at) > 86400 || p.seen && at < p.last-0.000001 {
		return errTime
	}
	if !p.seen {
		p.first = at
	}
	// Priming and padding can insert about one AAC frame of silence
	// around a cut. A clipped edge is never a measurement. If the
	// recording continues after a short pulse, it is a real error.
	const edge = 0.04
	if p.shortTail && (high || at-p.fall > edge) {
		return errDuration
	}
	if high && !p.high {
		p.rise, p.completeStart = at, p.seen && at-p.first >= edge
	}
	if p.high {
		duration := at - p.rise
		if duration > 0.32 {
			return errDuration
		}
		if !high && p.completeStart && duration >= 0.04 {
			if duration < 0.075 {
				p.shortTail, p.fall = true, at
			} else if len(p.starts) >= scanSeconds+2 {
				return errDuration
			} else {
				p.starts = append(p.starts, p.rise)
			}
		}
	}
	p.seen, p.last, p.high = true, at, high
	return nil
}

// Seconds into each of the ten whole seconds. Adjacent gaps identify
// the phase even when recording starts in the middle of a loop.
var onset = [...]float64{.4, .6, .2, .6, .2, .2, .6, .4, .2, .4}

func phase(times []float64) (int, error) {
	best := -1
candidate:
	for start := range onset {
		low, high := math.Inf(1), math.Inf(-1)
		for i, t := range times {
			at := (start + i) % len(onset)
			origin := t - float64(i) - onset[at]
			// OBS can pause briefly while restarting the ten-second clip.
			// Allow a forward step only at its known seam, with enough
			// pulses to identify it. Keep high to reject backwards jumps.
			// match still compares the original, unadjusted timestamps.
			if at == 0 && i > 0 && len(times) > minPairs {
				nominal := 1 + onset[0] - onset[len(onset)-1]
				if t-times[i-1] > nominal+0.25+1e-9 {
					continue candidate
				}
				low = math.Inf(1)
			}
			low, high = math.Min(low, origin), math.Max(high, origin)
			if high-low > 0.15+1e-9 {
				continue candidate
			}
		}
		// Refuse discontinuous tracks and multiple possible alignments.
		if best != -1 {
			return 0, errPattern
		}
		best = start
	}
	if best < 0 {
		return 0, errPattern
	}
	return best, nil
}

func match(video, audio []float64) (Result, error) {
	if len(video) < minPairs {
		return Result{}, errVideo
	}
	if len(audio) < minPairs {
		return Result{}, errAudio
	}
	v, err := phase(video)
	if err != nil {
		return Result{}, err
	}
	a, err := phase(audio)
	if err != nil {
		return Result{}, err
	}
	var deltas []float64
	var peak float64
	for i, flash := range video {
		for j, tone := range audio {
			if (v+i)%len(onset) != (a+j)%len(onset) {
				continue
			}
			diff := tone - flash
			// The ten-second pattern cannot distinguish complete loops.
			if math.Abs(diff) >= float64(len(onset))/2 {
				continue
			}
			deltas = append(deltas, diff)
			peak = math.Max(peak, math.Abs(diff))
			break
		}
	}
	if len(deltas) < minPairs || math.Abs(audio[0]-video[0]) >= float64(len(onset))/2 {
		return Result{}, errPattern
	}
	slices.Sort(deltas)
	n := len(deltas)
	median := (deltas[(n-1)/2] + deltas[n/2]) / 2
	return Result{
		Pairs: n, MedianMS: math.Round(median*10000) / 10,
		PeakMS: math.Round(peak*10000) / 10, WithinBudget: peak <= LimitMS/1000.0+1e-9,
	}, nil
}
