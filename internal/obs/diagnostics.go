package obs

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
)

type Diagnostics struct {
	Mode            string   `json:"mode"`
	VideoEncoder    string   `json:"videoEncoder"`
	AudioEncoder    string   `json:"audioEncoder"`
	KeyframeSeconds *int     `json:"keyframeSeconds,omitempty"`
	Warnings        []string `json:"warnings"`
	Streaming       bool     `json:"streaming"`
}

func (c *Client) parameter(ctx context.Context, category, key string) (string, error) {
	var value struct {
		Value   *string `json:"parameterValue"`
		Default *string `json:"defaultParameterValue"`
	}
	if err := c.request(ctx, "GetProfileParameter", map[string]string{"parameterCategory": category, "parameterName": key}, &value); err != nil {
		return "", err
	}
	if value.Value != nil {
		return *value.Value, nil
	}
	if value.Default != nil {
		return *value.Default, nil
	}
	return "", nil
}

func (c *Client) Inspect(ctx context.Context) (Diagnostics, error) {
	d := Diagnostics{Warnings: []string{}}
	var err error
	if d.Streaming, err = c.StreamActive(ctx); err != nil {
		return d, err
	}
	if d.Mode, err = c.parameter(ctx, "Output", "Mode"); err != nil {
		return d, err
	}
	var category, video, audio string
	switch strings.ToLower(d.Mode) {
	case "advanced":
		category, video, audio = "AdvOut", "Encoder", "AudioEncoder"
	case "simple":
		category, video, audio = "SimpleOutput", "StreamEncoder", "StreamAudioEncoder"
	default:
		d.Mode = ""
		d.Warnings = append(d.Warnings, "OBS 未返回可识别的输出模式，请在“设置 → 输出”检查直播编码和关键帧间隔。")
		return d, nil
	}
	if d.VideoEncoder, err = c.parameter(ctx, category, video); err != nil {
		return d, err
	}
	if d.AudioEncoder, err = c.parameter(ctx, category, audio); err != nil {
		return d, err
	}
	switch v := strings.ToLower(d.VideoEncoder); {
	case strings.Contains(v, "av1"), strings.Contains(v, "hevc"), strings.Contains(v, "h265"), strings.Contains(v, "vp9"):
		d.Warnings = append(d.Warnings, "当前视频编码与转推不兼容，请在 OBS“设置 → 输出 → 直播”选择 H.264。")
	case strings.Contains(v, "264"), strings.Contains(v, "avc"), v == "qsv", v == "nvenc", v == "amd", v == "obs_qsv11", v == "obs_qsv11_v2", v == "ffmpeg_nvenc":
	default:
		d.Warnings = append(d.Warnings, "无法从视频编码器名称确认 H.264，请检查 OBS 直播编码。")
	}
	switch a := strings.ToLower(d.AudioEncoder); {
	case strings.Contains(a, "aac"):
		d.Warnings = append(d.Warnings, "OBS 配置使用 AAC；实际 AAC-LC 配置以接入后的音频流为准。")
	case strings.Contains(a, "opus"), strings.Contains(a, "mp3"), strings.Contains(a, "pcm"), strings.Contains(a, "flac"):
		d.Warnings = append(d.Warnings, "当前音频编码与转推不兼容，请选择 AAC-LC。")
	default:
		d.Warnings = append(d.Warnings, "无法确认 AAC-LC，请检查 OBS 直播音频编码。")
	}
	if category == "AdvOut" {
		var profiles struct {
			Current string `json:"currentProfileName"`
		}
		if err = c.request(ctx, "GetProfileList", nil, &profiles); err != nil {
			return d, err
		}
		d.KeyframeSeconds = savedKeyframe(profiles.Current, d.VideoEncoder)
	}
	switch {
	case d.KeyframeSeconds == nil:
		d.Warnings = append(d.Warnings, "无法确定关键帧间隔，请在 OBS“设置 → 输出 → 高级 → 直播”确认设置为 2 秒。")
	case *d.KeyframeSeconds != 2:
		d.Warnings = append(d.Warnings, "当前配置文件中的关键帧间隔不是 2 秒。请在 OBS 高级输出的直播编码器中设为 2 秒。")
	}
	return d, nil
}

// obs-websocket v5 exposes basic.ini profile parameters; advanced encoder
// settings are separate. Only consult the local file if the selected profile
// name, output mode and encoder match the connected OBS instance.
func savedKeyframe(profile, encoder string) *int {
	root, err := openProfiles()
	if err != nil {
		return nil
	}
	defer root.Close()
	p, err := selectedProfile(root)
	if err != nil || p.Name != profile || encoder == "" {
		return nil
	}
	b, err := readFile(root, filepath.Join(p.dir, "basic.ini"))
	if err != nil || !strings.EqualFold(iniValue(b, "Output", "Mode"), "Advanced") || iniValue(b, "AdvOut", "Encoder") != encoder {
		return nil
	}
	b, err = readFile(root, filepath.Join(p.dir, "streamEncoder.json"))
	if err != nil {
		return nil
	}
	var v struct {
		Seconds *int `json:"keyint_sec"`
	}
	if json.Unmarshal(b, &v) != nil || v.Seconds == nil || *v.Seconds < 0 || *v.Seconds > 86400 {
		return nil
	}
	return v.Seconds
}
