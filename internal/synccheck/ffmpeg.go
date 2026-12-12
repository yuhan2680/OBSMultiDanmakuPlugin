package synccheck

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

var errFFmpeg = errors.New("未找到 FFmpeg，请安装可信版本并将其加入 PATH")

func demuxer(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".m4v":
		return "mov"
	case ".mkv", ".webm":
		return "matroska"
	case ".flv":
		return "flv"
	}
	return ""
}

// Both passes use the same container start, including edit lists. Resetting
// each track to its first decoded PTS would erase some real-world offsets.
func decodeFFmpeg(ctx context.Context, path string, v, a *track) error {
	format := demuxer(path)
	if format == "" {
		return errors.New("FFmpeg 模式支持 MP4、MOV、M4V、MKV、WebM 或 FLV 录像")
	}
	exe, err := exec.LookPath("ffmpeg")
	if err != nil || !filepath.IsAbs(exe) || !localVolume(exe) {
		return errFFmpeg
	}
	const y = "lavfi.signalstats.YAVG"
	const rms = "lavfi.astats.Overall.RMS_level"
	probes := []struct {
		index, flag, key, filter string
		threshold                float64
		track                    *track
	}{
		{"0:v:0", "-vf", y, "crop=iw/12:ih/12,format=yuv420p,signalstats,metadata=print:key=" + y + ":file=-", 160, v},
		{"0:a:0", "-af", rms, "aresample=8000,bandpass=f=880:t=h:w=100,asetnsamples=n=80:p=0,astats=metadata=1:reset=1,ametadata=print:key=" + rms + ":file=-", -44, a},
	}
	for _, p := range probes {
		// Force a local file demuxer. Never interpret a URL or playlist.
		cmd := exec.CommandContext(ctx, exe, "-hide_banner", "-nostdin", "-loglevel", "error", "-xerror",
			"-max_alloc", "134217728", "-threads", "2", "-filter_threads", "1", "-copyts", "-start_at_zero",
			"-protocol_whitelist", "file", "-f", format, "-t", strconv.Itoa(scanSeconds),
			"-i", "file:"+path, "-map", p.index, p.flag, p.filter, "-f", "null", "-")
		// Avoid inherited FFREPORT writing local filenames to a report file.
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(entry), "FFREPORT=") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		out, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			return errFFmpeg
		}
		parseErr := observations(out, p.track, p.key, p.threshold)
		if parseErr != nil {
			_ = cmd.Process.Kill()
		}
		waitErr := cmd.Wait()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if parseErr != nil {
			return parseErr
		}
		if waitErr != nil {
			return errDecode
		}
	}
	return nil
}

func observations(r io.Reader, p *track, key string, threshold float64) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024), 4096)
	pending := false
	var at float64
	count := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if _, raw, ok := strings.Cut(line, "pts_time:"); ok {
			n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if err != nil || pending {
				return errDecode
			}
			at, pending = n, true
			continue
		}
		if raw, ok := strings.CutPrefix(line, key+"="); ok {
			n, err := strconv.ParseFloat(raw, 64)
			count++
			// RMS on digital silence is -inf.
			if err != nil || !pending || math.IsNaN(n) || math.IsInf(n, 1) || count > scanSeconds*300 {
				return errDecode
			}
			if err = p.observe(at, n > threshold); err != nil {
				return err
			}
			pending = false
		}
	}
	if sc.Err() != nil || pending {
		return errDecode
	}
	return nil
}
