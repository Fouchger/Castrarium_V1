package mediainfo

import "testing"

func TestParse(t *testing.T) {
	info, err := parse([]byte(`{"format":{"duration":"3725.4"},"streams":[
		{"codec_type":"video","codec_name":"h264","width":1920,"height":1080,"pix_fmt":"yuv420p",
		 "avg_frame_rate":"24000/1001","tags":{"ENCODER":"Lavc libx264"}},
		{"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}},
		{"codec_type":"audio","codec_name":"aac","channels":2,"tags":{"language":"eng"}},
		{"codec_type":"audio","codec_name":"dts","profile":"DTS-HD MA","channels":6},
		{"codec_type":"subtitle","codec_name":"subrip","disposition":{"forced":1},"tags":{"language":"ara"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if info.VideoCodec != "x264" || info.VideoBitDepth != 8 || info.Resolution != "1920x1080" ||
		info.VideoFps != 23.976 || info.RunTime != "1:02:05" {
		t.Errorf("video = %+v", info)
	}
	if len(info.AudioStreams) != 2 || info.AudioStreams[0].Codec != "AAC" || info.AudioStreams[0].Channels != "2.0" ||
		info.AudioStreams[1].Codec != "DTS-HD MA" || info.AudioStreams[1].Channels != "5.1" ||
		info.AudioStreams[1].Language != "und" {
		t.Errorf("audio = %+v", info.AudioStreams)
	}
	if len(info.SubtitleStreams) != 1 || !info.SubtitleStreams[0].Forced || info.SubtitleStreams[0].Language != "ara" {
		t.Errorf("subtitles = %+v", info.SubtitleStreams)
	}
}
