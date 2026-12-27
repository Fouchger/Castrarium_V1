// Package mediainfo reads a video file's streams with ffprobe.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/MediaFiles/MediaInfo/VideoFileInfoReader.cs,
// MediaInfoFormatter.cs and src/Radarr.Api.V3/MovieFiles/MediaInfoResource.cs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
package mediainfo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
)

type sideData struct {
	Type              string `json:"side_data_type"`
	BlCompatibilityID int    `json:"dv_bl_signal_compatibility_id"`
}

type stream struct {
	CodecType      string            `json:"codec_type"`
	CodecName      string            `json:"codec_name"`
	CodecTag       string            `json:"codec_tag_string"`
	Profile        string            `json:"profile"`
	BitRate        string            `json:"bit_rate"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	PixelFormat    string            `json:"pix_fmt"`
	ColorPrimaries string            `json:"color_primaries"`
	ColorTransfer  string            `json:"color_transfer"`
	FieldOrder     string            `json:"field_order"`
	FrameRate      string            `json:"r_frame_rate"`
	Duration       string            `json:"duration"`
	Channels       int               `json:"channels"`
	ChannelLayout  string            `json:"channel_layout"`
	Tags           map[string]string `json:"tags"`
	Disposition    map[string]int    `json:"disposition"`
	SideData       []sideData        `json:"side_data_list"`
}

type probeOutput struct {
	Streams []stream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Frames []struct {
		SideData []sideData `json:"side_data_list"`
	} `json:"frames"`
}

const probeTimeout = 2 * time.Minute

// ffprobe runs ffprobe and returns its JSON.
func ffprobe(ctx context.Context, args ...string) ([]byte, error) {
	raw, err := exec.CommandContext(ctx, "ffprobe", append([]string{"-v", "error", "-print_format", "json"}, args...)...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("ffprobe: %s", strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	return raw, nil
}

func run(ctx context.Context, args ...string) (probeOutput, error) {
	var out probeOutput
	raw, err := ffprobe(ctx, args...)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out)
}

// Probe reads the file at path. It fails when ffprobe is not installed or
// cannot read the file, or the file holds no video or audio.
func Probe(ctx context.Context, path string) (*models.MediaInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	// A path starting with "-" would be read as an option.
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	out, err := run(ctx, "-probesize", "50000000", "-show_format", "-show_streams", abs)
	if err != nil {
		return nil, err
	}
	info, video := build(out, filepath.Base(path))
	if info == nil {
		return nil, errors.New("ffprobe: no video or audio streams")
	}
	// PQ may be HDR10, HDR10+ or neither: the first frame says which.
	if video != nil && video.ColorTransfer == "smpte2084" {
		if frames, err := run(ctx, "-read_intervals", "%+#1", "-select_streams", "v:0", "-show_frames", abs); err == nil && len(frames.Frames) > 0 {
			video.SideData = append(video.SideData, frames.Frames[0].SideData...)
			setDynamicRange(info, video)
		}
	}
	return info, nil
}

func build(out probeOutput, fileName string) (*models.MediaInfo, *stream) {
	var video *stream
	info := &models.MediaInfo{AudioStreams: []models.AudioStream{}, SubtitleStreams: []models.SubtitleStream{}}
	for i := range out.Streams {
		s := &out.Streams[i]
		switch s.CodecType {
		case "video":
			// Cover art often comes before the video itself.
			if video == nil || (video.CodecName == "mjpeg" || video.CodecName == "png") && s.CodecName != "mjpeg" && s.CodecName != "png" {
				video = s
			}
		case "audio":
			language := s.Tags["language"]
			if language == "" {
				language = "und"
			}
			info.AudioStreams = append(info.AudioStreams, models.AudioStream{
				Language: language, Title: streamTitle(s), Codec: audioCodec(s),
				Channels: audioChannels(s), ChannelPositions: s.ChannelLayout, Bitrate: bitrate(s),
			})
		case "subtitle":
			if s.Tags["language"] == "" {
				continue
			}
			info.SubtitleStreams = append(info.SubtitleStreams, models.SubtitleStream{
				Language: s.Tags["language"], Title: streamTitle(s), Format: s.CodecName,
				Forced: s.Disposition["forced"] == 1, HearingImpaired: s.Disposition["hearing_impaired"] == 1,
			})
		}
	}
	if video == nil && len(info.AudioStreams) == 0 {
		return nil, nil
	}
	duration := out.Format.Duration
	if video != nil {
		info.VideoBitDepth = bitDepth(video.PixelFormat)
		info.VideoBitrate = bitrate(video)
		info.VideoCodec = videoCodec(video, fileName)
		info.VideoFps = math.Round(ratio(video.FrameRate)*1000) / 1000
		info.Resolution = fmt.Sprintf("%dx%d", video.Width, video.Height)
		info.ScanType = "Progressive"
		switch video.FieldOrder {
		case "tt", "bb", "tb", "bt":
			info.ScanType = "Interlaced"
		}
		if v, _ := strconv.ParseFloat(video.Duration, 64); v > 0 {
			duration = video.Duration
		}
		setDynamicRange(info, video)
	}
	seconds, _ := strconv.ParseFloat(duration, 64)
	info.RunTime = runTime(int(seconds))
	return info, video
}

func streamTitle(s *stream) string {
	if t := strings.TrimSpace(s.Tags["title"]); t != "" {
		return t
	}
	return strings.TrimSpace(s.Tags["name"])
}

func bitrate(s *stream) int64 {
	for _, v := range []string{s.BitRate, s.Tags["BPS"]} {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

func ratio(v string) float64 {
	a, b, ok := strings.Cut(v, "/")
	n, _ := strconv.ParseFloat(a, 64)
	if !ok {
		return n
	}
	d, _ := strconv.ParseFloat(b, 64)
	if d == 0 {
		return 0
	}
	return n / d
}

var deepPixelFormat = regexp.MustCompile(`(?:p|gray)(9|10|12|14|16)(?:le|be)?$|^p0(10|12|16)`)

func bitDepth(pixelFormat string) int {
	if m := deepPixelFormat.FindStringSubmatch(pixelFormat); m != nil {
		n, _ := strconv.Atoi(m[1] + m[2])
		return n
	}
	return 8
}

func runTime(seconds int) string {
	if h := seconds / 3600; h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

var channelPosition = regexp.MustCompile(`^\d\.\d`)

func audioChannels(s *stream) float64 {
	if v, err := strconv.ParseFloat(channelPosition.FindString(s.ChannelLayout), 64); err == nil && v > 0 {
		return v
	}
	return float64(s.Channels)
}

func audioCodec(s *stream) string {
	format, profile := s.CodecName, s.Profile
	switch {
	case s.CodecTag == "thd+":
		return "TrueHD Atmos"
	case format == "truehd":
		if profile == "Dolby TrueHD + Dolby Atmos" {
			return "TrueHD Atmos"
		}
		return "TrueHD"
	case format == "flac":
		return "FLAC"
	case format == "dts":
		switch profile {
		case "DTS:X", "DTS-HD MA + DTS:X", "DTS-HD MA + DTS:X IMAX":
			return "DTS-X"
		case "DTS-HD MA", "DTS-ES", "DTS-HD HRA", "DTS Express", "DTS 96/24":
			return profile
		}
		return "DTS"
	case s.CodecTag == "ec+3":
		return "EAC3 Atmos"
	case format == "eac3":
		if profile == "Dolby Digital Plus + Dolby Atmos" {
			return "EAC3 Atmos"
		}
		return "EAC3"
	case format == "ac3":
		return "AC3"
	case format == "aac":
		if s.CodecTag == "A_AAC/MPEG4/LC/SBR" || profile == "HE-AAC" {
			return "HE-AAC"
		}
		if profile == "xHE-AAC" {
			return profile
		}
		return "AAC"
	case format == "mp3" || format == "mp2":
		return strings.ToUpper(format)
	case format == "opus":
		return "Opus"
	case strings.HasPrefix(format, "pcm_") || strings.HasPrefix(format, "adpcm_"):
		return "PCM"
	case format == "vorbis":
		return "Vorbis"
	case format == "wmav1" || format == "wmav2" || format == "wmapro":
		return "WMA"
	}
	return format
}

// sceneMatch is the first of tokens the file name uses, else the last.
func sceneMatch(fileName string, tokens ...string) string {
	name := strings.ToLower(strings.TrimSuffix(fileName, filepath.Ext(fileName)))
	for _, t := range tokens {
		if strings.Contains(name, strings.ToLower(t)) {
			return t
		}
	}
	return tokens[len(tokens)-1]
}

func videoCodec(s *stream, fileName string) string {
	format, tag := s.CodecName, s.CodecTag
	switch {
	case format == "":
		return ""
	case tag == "x264":
		return "x264"
	case format == "h264":
		return sceneMatch(fileName, "AVC", "x264", "h264")
	case tag == "x265":
		return "x265"
	case format == "hevc":
		return sceneMatch(fileName, "HEVC", "x265", "h265")
	case tag == "x266":
		return "x266"
	case format == "vvc":
		return sceneMatch(fileName, "VVC", "x266", "h266")
	case format == "mpeg2video":
		return "MPEG2"
	case format == "mpeg1video":
		return "MPEG"
	case format == "mpeg4" || strings.Contains(format, "msmpeg4"):
		switch {
		case strings.EqualFold(tag, "XVID"):
			return "XviD"
		case tag == "DIV3" || tag == "DX50" || strings.EqualFold(tag, "DIVX"):
			return "DivX"
		}
		return ""
	case format == "vc1" || format == "av1" || format == "vp7" || format == "vp8" || format == "vp9":
		return strings.ToUpper(format)
	case strings.Contains(format, "vp6"):
		return "VP6"
	case format == "wmv1" || format == "wmv2" || format == "wmv3":
		return "WMV"
	}
	switch format {
	case "qtrle", "rpza", "rv10", "rv20", "rv30", "rv40", "cinepak", "rawvideo", "msvideo1":
		return ""
	}
	return format
}

// dynamicRangeType is Radarr's HDR format of a video stream, "" for SDR.
func dynamicRangeType(s *stream) string {
	if bitDepth(s.PixelFormat) < 10 {
		return ""
	}
	find := func(kind string) *sideData {
		for i := range s.SideData {
			if strings.EqualFold(s.SideData[i].Type, kind) {
				return &s.SideData[i]
			}
		}
		return nil
	}
	plus := find("HDR Dynamic Metadata SMPTE2094-40 (HDR10+)") != nil
	if dovi := find("DOVI configuration record"); dovi != nil {
		switch dovi.BlCompatibilityID {
		case 1, 6:
			if plus {
				return "DV HDR10Plus"
			}
			return "DV HDR10"
		case 2:
			return "DV SDR"
		case 4:
			return "DV HLG"
		}
		return "DV"
	}
	if s.ColorPrimaries != "bt2020" {
		return ""
	}
	switch s.ColorTransfer {
	case "arib-std-b67":
		return "HLG"
	case "smpte2084":
		switch {
		case plus:
			return "HDR10Plus"
		case find("Mastering display metadata") != nil || find("Content light level metadata") != nil:
			return "HDR10"
		}
		return "PQ"
	}
	return ""
}

func setDynamicRange(info *models.MediaInfo, video *stream) {
	info.VideoDynamicRangeType = dynamicRangeType(video)
	info.VideoDynamicRange = ""
	if info.VideoDynamicRangeType != "" {
		info.VideoDynamicRange = "HDR"
	}
}
