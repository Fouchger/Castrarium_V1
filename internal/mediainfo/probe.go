// Episode files' media info. The codec and
// channel names follow Sonarr's MediaInfoFormatter (GPL-3.0),
// https://github.com/Sonarr/Sonarr (commit f8e9c8e).
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package mediainfo

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type AudioStream struct {
	Language string `json:"language"`
	Title    string `json:"title,omitempty"`
	Codec    string `json:"codec"`
	Channels string `json:"channels"`
	Bitrate  int64  `json:"bitrate,omitempty"`
}

type SubtitleStream struct {
	Language        string `json:"language"`
	Title           string `json:"title,omitempty"`
	Format          string `json:"format"`
	Forced          bool   `json:"forced"`
	HearingImpaired bool   `json:"hearingImpaired"`
}

type Info struct {
	VideoCodec      string           `json:"videoCodec"`
	VideoBitDepth   int              `json:"videoBitDepth,omitempty"`
	VideoBitrate    int64            `json:"videoBitrate,omitempty"`
	VideoFps        float64          `json:"videoFps,omitempty"`
	Resolution      string           `json:"resolution,omitempty"`
	RunTime         string           `json:"runTime,omitempty"`
	AudioStreams    []AudioStream    `json:"audioStreams"`
	SubtitleStreams []SubtitleStream `json:"subtitleStreams"`
}

type ffStream struct {
	CodecType        string `json:"codec_type"`
	CodecName        string `json:"codec_name"`
	Profile          string `json:"profile"`
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	PixFmt           string `json:"pix_fmt"`
	BitsPerRawSample string `json:"bits_per_raw_sample"`
	BitRate          string `json:"bit_rate"`
	AvgFrameRate     string `json:"avg_frame_rate"`
	Channels         int    `json:"channels"`
	Disposition      struct {
		AttachedPic     int `json:"attached_pic"`
		Forced          int `json:"forced"`
		HearingImpaired int `json:"hearing_impaired"`
	} `json:"disposition"`
	Tags map[string]string `json:"tags"`
}

// ProbeEpisode reads the media info of an episode file, in Sonarr's terms;
// Probe is the movie file counterpart, in Radarr's.
func ProbeEpisode(ctx context.Context, path string) (*Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := ffprobe(ctx, "-show_format", "-show_streams", "-i", path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return parse(out)
}

func parse(out []byte) (*Info, error) {
	var probe struct {
		Streams []ffStream `json:"streams"`
		Format  struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &probe); err != nil {
		return nil, err
	}
	info := &Info{AudioStreams: []AudioStream{}, SubtitleStreams: []SubtitleStream{}}
	if seconds, err := strconv.ParseFloat(probe.Format.Duration, 64); err == nil {
		t := int(seconds)
		info.RunTime = fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	for _, s := range probe.Streams {
		bitrate, _ := strconv.ParseInt(s.BitRate, 10, 64)
		switch s.CodecType {
		case "video":
			if info.VideoCodec != "" || s.Disposition.AttachedPic == 1 {
				continue
			}
			info.VideoCodec = episodeVideoCodec(s.CodecName, s.Tags["ENCODER"])
			info.VideoBitDepth = episodeBitDepth(s)
			info.VideoBitrate = bitrate
			info.VideoFps = frameRate(s.AvgFrameRate)
			if s.Width > 0 {
				info.Resolution = fmt.Sprintf("%dx%d", s.Width, s.Height)
			}
		case "audio":
			info.AudioStreams = append(info.AudioStreams, AudioStream{
				Language: language(s.Tags), Title: s.Tags["title"],
				Codec: episodeAudioCodec(s.CodecName, s.Profile), Channels: channels(s.Channels),
				Bitrate: bitrate,
			})
		case "subtitle":
			info.SubtitleStreams = append(info.SubtitleStreams, SubtitleStream{
				Language: language(s.Tags), Title: s.Tags["title"], Format: s.CodecName,
				Forced:          s.Disposition.Forced == 1,
				HearingImpaired: s.Disposition.HearingImpaired == 1,
			})
		}
	}
	return info, nil
}

func language(tags map[string]string) string {
	if l := tags["language"]; l != "" {
		return l
	}
	return "und"
}

// episodeVideoCodec names H.264 and H.265 as Sonarr does: x264/x265 when the stream
// says that encoder made it, otherwise h264/h265.
func episodeVideoCodec(name, encoder string) string {
	encoder = strings.ToLower(encoder)
	switch name {
	case "h264":
		if strings.Contains(encoder, "x264") {
			return "x264"
		}
		return "h264"
	case "hevc":
		if strings.Contains(encoder, "x265") {
			return "x265"
		}
		return "h265"
	case "av1", "vp9", "vc1":
		return strings.ToUpper(name)
	case "mpeg2video":
		return "MPEG2"
	case "mpeg4":
		return "XviD"
	}
	return name
}

func episodeAudioCodec(name, profile string) string {
	switch name {
	case "eac3":
		if strings.Contains(profile, "Atmos") {
			return "EAC3 Atmos"
		}
		return "EAC3"
	case "truehd":
		if strings.Contains(profile, "Atmos") {
			return "TrueHD Atmos"
		}
		return "TrueHD"
	case "dts":
		switch {
		case strings.HasPrefix(profile, "DTS-HD MA") && strings.Contains(profile, "DTS:X"):
			return "DTS-X"
		case strings.HasPrefix(profile, "DTS-HD MA"):
			return "DTS-HD MA"
		case strings.HasPrefix(profile, "DTS-HD"):
			return "DTS-HD HRA"
		case profile == "DTS-ES":
			return "DTS-ES"
		}
		return "DTS"
	case "opus":
		return "Opus"
	case "vorbis":
		return "Vorbis"
	}
	if strings.HasPrefix(name, "pcm_") {
		return "PCM"
	}
	return strings.ToUpper(name)
}

func channels(n int) string {
	switch n {
	case 0:
		return ""
	case 6:
		return "5.1"
	case 7:
		return "6.1"
	case 8:
		return "7.1"
	}
	return fmt.Sprintf("%d.0", n)
}

func episodeBitDepth(s ffStream) int {
	if n, err := strconv.Atoi(s.BitsPerRawSample); err == nil && n > 0 {
		return n
	}
	switch {
	case strings.Contains(s.PixFmt, "12le"):
		return 12
	case strings.Contains(s.PixFmt, "10le"):
		return 10
	case s.PixFmt != "":
		return 8
	}
	return 0
}

// frameRate turns ffprobe's "24000/1001" into 23.976.
func frameRate(rate string) float64 {
	num, den, _ := strings.Cut(rate, "/")
	n, _ := strconv.ParseFloat(num, 64)
	d, _ := strconv.ParseFloat(den, 64)
	if d == 0 {
		return 0
	}
	return float64(int(n/d*1000+0.5)) / 1000
}
