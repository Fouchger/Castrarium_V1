package mediainfo

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const sample = `{"streams":[
 {"codec_type":"video","codec_name":"mjpeg"},
 {"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"pix_fmt":"yuv420p10le",
  "color_primaries":"bt2020","color_transfer":"smpte2084","r_frame_rate":"24000/1001",
  "side_data_list":[{"side_data_type":"Mastering display metadata"}]},
 {"codec_type":"audio","codec_name":"dts","profile":"DTS-HD MA","channels":6,"channel_layout":"5.1(side)","tags":{"language":"eng","BPS":"3000000"}},
 {"codec_type":"audio","codec_name":"aac","channels":2},
 {"codec_type":"subtitle","codec_name":"subrip","tags":{"language":"fre","title":"SDH"},"disposition":{"hearing_impaired":1}},
 {"codec_type":"subtitle","codec_name":"subrip"}
],"format":{"duration":"5025.4"}}`

func TestBuild(t *testing.T) {
	var out probeOutput
	if err := json.Unmarshal([]byte(sample), &out); err != nil {
		t.Fatal(err)
	}
	info, _ := build(out, "Movie.2160p.x265.mkv")
	if info.VideoCodec != "x265" || info.VideoBitDepth != 10 || info.VideoDynamicRangeType != "HDR10" ||
		info.VideoDynamicRange != "HDR" || info.Resolution != "3840x2160" || info.RunTime != "1:23:45" ||
		info.VideoFps != 23.976 || info.ScanType != "Progressive" {
		t.Errorf("video = %+v", info)
	}
	if len(info.AudioStreams) != 2 || info.AudioStreams[0].Codec != "DTS-HD MA" || info.AudioStreams[0].Channels != 5.1 ||
		info.AudioStreams[0].Bitrate != 3000000 || info.AudioStreams[1].Language != "und" {
		t.Errorf("audio = %+v", info.AudioStreams)
	}
	if len(info.SubtitleStreams) != 1 || !info.SubtitleStreams[0].HearingImpaired {
		t.Errorf("subtitles = %+v", info.SubtitleStreams)
	}
	if empty, _ := build(probeOutput{}, "x.mkv"); empty != nil {
		t.Error("a file with no streams has no media info")
	}
}

// With ffmpeg installed, as in the app's image, a real file is read and a
// broken one refused.
func TestProbe(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	video := filepath.Join(dir, "-movie.mkv")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=duration=1:size=320x240:rate=24",
		"-f", "lavfi", "-i", "sine=duration=1", "-c:v", "mpeg4", "-c:a", "aac", video).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	info, err := Probe(context.Background(), video)
	if err != nil || info.Resolution != "320x240" || len(info.AudioStreams) != 1 || info.AudioStreams[0].Codec != "AAC" {
		t.Fatalf("info = %+v, err = %v", info, err)
	}
	broken := filepath.Join(dir, "broken.mkv")
	if err := os.WriteFile(broken, []byte("not a video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Probe(context.Background(), broken); err == nil {
		t.Error("want an error for a file that is not a video")
	}
}
