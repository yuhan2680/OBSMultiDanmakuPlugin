package synccheck

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"math"
	"os"
	"time"
)

const PlayerSchema = "multistream.player-check/v1"

var roles = [...]string{"local", "youtube", "bilibili", "twitch"}
var names = [...]string{"本机对照", "YouTube", "哔哩哔哩", "Twitch"}

type PlayerSample struct {
	Source       string `json:"source"`
	*Result      `json:",omitempty"`
	DifferenceMS *float64 `json:"differenceFromLocalMs,omitempty"`
	DuplicateOf  string   `json:"duplicateOf,omitempty"`
	Problem      string   `json:"problem,omitempty"`
}

type Players struct {
	Schema   string          `json:"schema"`
	Measured time.Time       `json:"measuredUtc"`
	LimitMS  int             `json:"limitMs"`
	Samples  [4]PlayerSample `json:"samples"`
}

// The labels are chosen by the operator. Neither a successful measurement
// nor four different files prove where or when a recording was made.
func PlayerNames() [4]string { return names }

func (p Players) WithinBudget() bool {
	for _, sample := range p.Samples {
		if sample.Result == nil || sample.Problem != "" || sample.DuplicateOf != "" || !sample.WithinBudget {
			return false
		}
	}
	return true
}

var errChanged = errors.New("录像在检查时发生变化，请在录制完成后重新选择")

// Never include a file name, file size or digest in the exported report.
// The digest is kept only inside one comparison to catch copies and aliases.
func recordingDigest(ctx context.Context, path string, info os.FileInfo) ([32]byte, error) {
	var id [32]byte
	f, err := os.Open(path)
	if err != nil {
		return id, errFile
	}
	defer f.Close()
	current, statErr := f.Stat()
	if statErr != nil || !sameRecording(current, info) {
		return id, errChanged
	}
	reader := io.LimitReader(f, info.Size()+1)
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return id, err
		}
		n, err := reader.Read(buf)
		total += int64(n)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return id, errFile
		}
	}
	if total != info.Size() {
		return id, errChanged
	}
	h.Sum(id[:0])
	return id, nil
}

func sameRecording(a, b os.FileInfo) bool {
	return a != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// Problem returns only fixed local explanations. Never embed a decoder,
// operating system or file-system error string in a shareable report.
func Problem(err error) string {
	if errors.Is(err, context.Canceled) {
		return "检查已取消"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "检查超时，请使用更短的录像"
	}
	for _, reason := range []error{errChanged, errMFUnavailable, errFile, errPattern, errTime, errDuration, errCoverage, errVideo, errAudio, errDecode, errTimeline, errFFmpeg, errNativeFormat, errFFmpegFormat} {
		if errors.Is(err, reason) {
			return reason.Error()
		}
	}
	return errDecode.Error()
}

func measurePlayer(ctx context.Context, path string, useFFmpeg bool, prior map[[32]byte]int, index int) (PlayerSample, error) {
	sample := PlayerSample{Source: roles[index]}
	local, err := localPath(path)
	if err != nil {
		return sample, err
	}
	info, err := os.Stat(local)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxInput {
		return sample, errFile
	}
	digest, err := recordingDigest(ctx, local, info)
	if err != nil {
		return sample, err
	}
	if prev, ok := prior[digest]; ok {
		sample.DuplicateOf = roles[prev]
		sample.Problem = "与「" + names[prev] + "」的录像相同，请重新选择"
		return sample, nil
	}
	result, err := analyzeTracks(ctx, local, useFFmpeg, &track{}, &track{})
	after, statErr := os.Stat(local)
	if statErr != nil || !sameRecording(after, info) {
		return sample, errChanged
	}
	prior[digest] = index
	if err != nil {
		return sample, err
	}
	sample.Result = &result
	return sample, nil
}

// ComparePlayers compares one local control and three player recordings,
// serially to keep peak decoder memory independent of the input count.
func ComparePlayers(ctx context.Context, paths [4]string, useFFmpeg bool) (Players, error) {
	p := Players{Schema: PlayerSchema, Measured: time.Now().UTC(), LimitMS: LimitMS}
	prior := make(map[[32]byte]int)
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			return Players{}, err
		}
		sampleCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		sample, err := measurePlayer(sampleCtx, path, useFFmpeg, prior, i)
		cancel()
		if ctx.Err() != nil {
			return Players{}, ctx.Err()
		}
		if err != nil {
			sample.Problem = Problem(err)
		}
		if base := p.Samples[0].Result; base != nil && sample.Result != nil && i != 0 {
			delta := math.Round((sample.MedianMS-base.MedianMS)*10) / 10
			sample.DifferenceMS = &delta
		}
		p.Samples[i] = sample
	}
	return p, nil
}
