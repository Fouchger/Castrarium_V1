package models

import "testing"

func TestParseQuality(t *testing.T) {
	cases := []struct{ title, want string }{
		// The names reported in issue #288.
		{"Movie.2024.1080p.BluRay.x264", "Bluray-1080p"},
		{"Movie.2024.1080p.WEB-DL.DDP5.1.H.264-GRP", "WEBDL-1080p"},
		{"Movie.2024.2160p.UHD.BluRay.x265-GRP", "Bluray-2160p"},
		{"Show.S02E03.720p.HDTV.x264-GRP", "HDTV-720p"},

		{"Oppenheimer.2023.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.TrueHD.7.1.Atmos-FGT", "Remux-2160p"},
		{"Heat.1995.1080p.BluRay.REMUX.AVC.DTS-HD.MA.5.1-EPSiLON", "Remux-1080p"},
		{"Heat (1995) BDRemux 1080p", "Remux-1080p"},
		{"Dune.Part.Two.2024.UHD.BluRay.2160p.TrueHD.Atmos.7.1.DV.HEVC-FLUX", "Bluray-2160p"},
		{"Dune.2021.1080p.UHD.BluRay.DD+7.1.x264-GRP", "Bluray-1080p"},
		{"The.Matrix.1999.4K.UHD.BluRay.x265-GRP", "Bluray-2160p"},
		{"Arrival.2016.720p.BRRip.x264.AAC", "Bluray-720p"},
		{"Arrival 2016 1080p Blu-ray x264", "Bluray-1080p"},
		{"Severance.S02E01.2160p.ATVP.WEB-DL.DDP5.1.DV.H.265-NTb", "WEBDL-2160p"},
		{"Severance S02E01 1080p WEB H264-SuccessfulCrab", "WEBDL-1080p"},
		{"The.Bear.S03E01.720p.AMZN.WEBRip.x264-GalaxyTV", "WEBRip-720p"},
		{"Movie.2024.WEB-Rip.1080p.x265", "WEBRip-1080p"},
		{"Movie.2024.WEB.DL.2160p", "WEBDL-2160p"},
		{"[Group] Show - 05 (WEB 1080p) [ABCD1234]", "WEBDL-1080p"},
		{"The.Office.US.S01E01.HDTV.XviD-LOL", "SDTV"},
		{"Show.S01E01.480p.HDTV.x264", "SDTV"},
		{"Show.S01E01.PDTV.XviD", "SDTV"},
		{"Movie.2001.DVDRip.XviD-GRP", "DVD"},
		{"Movie.2001.NTSC.DVD.REMUX", "DVD"},
		{"Movie.2007.1080p.HDDVD.x264", "Bluray-1080p"},

		// "Web" in a title is not a source tag.
		{"Charlottes.Web.2006.1080p.BluRay.x264", "Bluray-1080p"},
		{"Charlottes.Web.2006.720p.HDTV.x264", "HDTV-720p"},
		{"Charlottes.Web.2006.1080p.x264", "Unknown"},
		{"Charlottes.Web.2006.1080p.WEB.x264", "WEBDL-1080p"},

		// Not enough to place on the ladder.
		{"Movie.2024.1080p.x264-GRP", "Unknown"},
		{"Movie.2024.BluRay.x264-GRP", "Unknown"},
		{"Movie.2024.HDTS.1080p.x264", "Unknown"},
		{"Movie.2024.DVDScr.XviD", "Unknown"},
		{"Movie (2024).mkv", "Unknown"},
	}
	for _, c := range cases {
		if got := ParseQuality(c.title); got != c.want {
			t.Errorf("ParseQuality(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

// A file already named with one of our own labels (as Library Import finds
// them) must parse back to that label.
func TestParseQualityLadderRoundTrip(t *testing.T) {
	for _, q := range QualityLadder {
		name := "Movie (2024) " + q + ".mkv"
		if got := ParseQuality(name); got != q {
			t.Errorf("ParseQuality(%q) = %q, want %q", name, got, q)
		}
	}
}

func TestQualityKnown(t *testing.T) {
	for quality, want := range map[string]bool{"": false, QualityUnknown: false, ParseQuality("Show S01E01.mkv"): false, ParseQuality("Show.S01E01.1080p.WEB-DL.mkv"): true} {
		if got := QualityKnown(quality); got != want {
			t.Errorf("QualityKnown(%q) = %v, want %v", quality, got, want)
		}
	}
}
