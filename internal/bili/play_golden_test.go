package bili

import (
	"testing"
)

func TestSelectStream_DashPriority(t *testing.T) {
	// Test case from BiliFlow: akam must be sorted before resolution, not removed
	// Priority: (akam, -height, av01, -tbr)

	data := &PlayURLData{
		Quality: 80,
		Format:  "dash",
		Dash: DashData{
			Video: []Stream{
				{ID: 80, BaseURL: "https://akam.example.com/video_1080p.m4s", Width: 1920, Height: 1080, Codecs: "avc1.640028", Bandwidth: 5000000, FrameRate: "30/1"},
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_av1.m4s", Width: 1920, Height: 1080, Codecs: "av01.0.05M.08", Bandwidth: 4000000, FrameRate: "30/1"},
				{ID: 64, BaseURL: "https://upos.example.com/video_720p.m4s", Width: 1280, Height: 720, Codecs: "avc1.4d401f", Bandwidth: 2500000, FrameRate: "30/1"},
			},
			Audio: []Stream{
				{ID: 30280, BaseURL: "https://upos.example.com/audio.m4s", Bandwidth: 128000, Codecs: "mp4a.40.2"},
			},
		},
	}

	// Test with allowAkam=false (default) - akam should be deprioritized
	stream, err := SelectStream(data, 80, "av01", false)
	if err != nil {
		t.Fatalf("SelectStream failed: %v", err)
	}
	// Should pick 1080p AV1 over 1080p AVC (codec preference)
	// And should NOT pick akam even though it's 1080p
	if stream.IsAkam {
		t.Errorf("Expected non-akam stream when allowAkam=false, got akam")
	}
	if stream.Codecs != "av01.0.05M.08" {
		t.Errorf("Expected AV1 codec, got %s", stream.Codecs)
	}

	// Test with allowAkam=true - akam should be PREFERRED (sorted first)
	// But AV1 codec preference might still win if akam is not AV1
	// Create test with akam being AV1
	data2 := &PlayURLData{
		Quality: 80,
		Format:  "dash",
		Dash: DashData{
			Video: []Stream{
				{ID: 80, BaseURL: "https://akam.example.com/video_1080p_av1.m4s", Width: 1920, Height: 1080, Codecs: "av01.0.05M.08", Bandwidth: 4000000, FrameRate: "30/1"},
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_avc.m4s", Width: 1920, Height: 1080, Codecs: "avc1.640028", Bandwidth: 5000000, FrameRate: "30/1"},
			},
			Audio: []Stream{
				{ID: 30280, BaseURL: "https://upos.example.com/audio.m4s", Bandwidth: 128000, Codecs: "mp4a.40.2"},
			},
		},
	}
	stream2, err := SelectStream(data2, 80, "av01", true)
	if err != nil {
		t.Fatalf("SelectStream failed: %v", err)
	}
	if !stream2.IsAkam {
		t.Errorf("Expected akam AV1 stream when allowAkam=true, got non-akam")
	}
}

func TestSelectStream_ResolutionPriority(t *testing.T) {
	// Test resolution priority: higher resolution is preferred when available
	// The algorithm prefers higher quality (height) over matching preferQuality exactly
	data := &PlayURLData{
		Quality: 80,
		Format:  "dash",
		Dash: DashData{
			Video: []Stream{
				{ID: 64, BaseURL: "https://upos.example.com/video_720p.m4s", Width: 1280, Height: 720, Codecs: "avc1.4d401f", Bandwidth: 2500000, FrameRate: "30/1"},
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p.m4s", Width: 1920, Height: 1080, Codecs: "avc1.640028", Bandwidth: 5000000, FrameRate: "30/1"},
				{ID: 112, BaseURL: "https://upos.example.com/video_4k.m4s", Width: 3840, Height: 2160, Codecs: "avc1.640028", Bandwidth: 15000000, FrameRate: "30/1"},
			},
			Audio: []Stream{
				{ID: 30280, BaseURL: "https://upos.example.com/audio.m4s", Bandwidth: 128000, Codecs: "mp4a.40.2"},
			},
		},
	}

	stream, err := SelectStream(data, 80, "avc", false)
	if err != nil {
		t.Fatalf("SelectStream failed: %v", err)
	}
	// Higher quality (4K) is preferred when available
	// This matches BiliFlow behavior: quality ceiling is the max available
	if stream.Height != 2160 {
		t.Errorf("Expected 4K (height=2160) as highest available, got height=%d", stream.Height)
	}
}

func TestSelectStream_AV1Tiebreaker(t *testing.T) {
	// Test AV1 as tiebreaker for same resolution and bandwidth
	data := &PlayURLData{
		Quality: 80,
		Format:  "dash",
		Dash: DashData{
			Video: []Stream{
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_avc.m4s", Width: 1920, Height: 1080, Codecs: "avc1.640028", Bandwidth: 4000000, FrameRate: "30/1"},
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_av1.m4s", Width: 1920, Height: 1080, Codecs: "av01.0.05M.08", Bandwidth: 4000000, FrameRate: "30/1"},
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_hevc.m4s", Width: 1920, Height: 1080, Codecs: "hev1.1.6.L93.90", Bandwidth: 4000000, FrameRate: "30/1"},
			},
			Audio: []Stream{
				{ID: 30280, BaseURL: "https://upos.example.com/audio.m4s", Bandwidth: 128000, Codecs: "mp4a.40.2"},
			},
		},
	}

	// Prefer AV1 - should win due to codec bonus
	stream, err := SelectStream(data, 80, "av01", false)
	if err != nil {
		t.Fatalf("SelectStream failed: %v", err)
	}
	if stream.Codecs != "av01.0.05M.08" {
		t.Errorf("Expected AV1, got %s", stream.Codecs)
	}

	// Prefer HEVC - should win due to codec bonus
	stream2, err := SelectStream(data, 80, "hev1", false)
	if err != nil {
		t.Fatalf("SelectStream failed: %v", err)
	}
	if stream2.Codecs != "hev1.1.6.L93.90" {
		t.Errorf("Expected HEVC, got %s", stream2.Codecs)
	}
}

func TestSelectStream_FPS60Fallback(t *testing.T) {
	// Test fps ≤ 60 fallback rule
	data := &PlayURLData{
		Quality: 80,
		Format:  "dash",
		Dash: DashData{
			Video: []Stream{
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_60fps.m4s", Width: 1920, Height: 1080, Codecs: "avc1.640028", Bandwidth: 5000000, FrameRate: "60/1"},
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_120fps.m4s", Width: 1920, Height: 1080, Codecs: "avc1.640028", Bandwidth: 6000000, FrameRate: "120/1"},
				{ID: 80, BaseURL: "https://upos.example.com/video_1080p_30fps.m4s", Width: 1920, Height: 1080, Codecs: "avc1.640028", Bandwidth: 4000000, FrameRate: "30/1"},
			},
			Audio: []Stream{
				{ID: 30280, BaseURL: "https://upos.example.com/audio.m4s", Bandwidth: 128000, Codecs: "mp4a.40.2"},
			},
		},
	}

	stream, err := SelectStream(data, 80, "avc", false)
	if err != nil {
		t.Fatalf("SelectStream failed: %v", err)
	}
	// Should pick 60fps (≤60) over 120fps (>60)
	// 30fps is also ≤60 but 60fps is higher
	fps := parseFPS(stream.FrameRate)
	if fps > 60 {
		t.Errorf("Expected fps ≤ 60, got %f", fps)
	}
	if fps != 60 {
		t.Errorf("Expected 60fps as highest ≤60, got %f", fps)
	}
}

func TestSelectStream_DurlFallback(t *testing.T) {
	// Test DURL fallback when no DASH
	data := &PlayURLData{
		Quality: 80,
		Format:  "flv",
		DURL: []DURLData{
			{Order: 1, URL: "https://upos.example.com/video.flv", Length: 3600000, Size: 50000000, BackupURL: []string{"https://backup.example.com/video.flv"}},
		},
	}

	stream, err := SelectStream(data, 80, "avc", false)
	if err != nil {
		t.Fatalf("SelectStream failed: %v", err)
	}
	if stream.IsDash {
		t.Errorf("Expected non-DASH stream")
	}
	if stream.VideoURL != "https://upos.example.com/video.flv" {
		t.Errorf("Expected DURL URL, got %s", stream.VideoURL)
	}
}

func TestStreamPriority_AkamDeprioritized(t *testing.T) {
	s1 := Stream{ID: 80, BaseURL: "https://akam.example.com/video.m4s", Height: 1080, Bandwidth: 5000000, Codecs: "avc1.640028", FrameRate: "30/1"}
	s2 := Stream{ID: 80, BaseURL: "https://upos.example.com/video.m4s", Height: 1080, Bandwidth: 5000000, Codecs: "avc1.640028", FrameRate: "30/1"}

	p1 := streamPriority(s1, 80, "avc", false)
	p2 := streamPriority(s2, 80, "avc", false)

	if p1 <= p2 {
		t.Errorf("Expected akam stream to have higher priority value (worse), got p1=%d p2=%d", p1, p2)
	}
}

func TestStreamPriority_ResolutionOrder(t *testing.T) {
	s1 := Stream{ID: 64, BaseURL: "https://upos.example.com/720p.m4s", Height: 720, Bandwidth: 2500000, Codecs: "avc1.4d401f", FrameRate: "30/1"}
	s2 := Stream{ID: 80, BaseURL: "https://upos.example.com/1080p.m4s", Height: 1080, Bandwidth: 5000000, Codecs: "avc1.640028", FrameRate: "30/1"}

	p1 := streamPriority(s1, 80, "avc", false)
	p2 := streamPriority(s2, 80, "avc", false)

	if p1 <= p2 {
		t.Errorf("Expected 1080p to have better (lower) priority than 720p when preferQuality=80, got p1=%d p2=%d", p1, p2)
	}
}

func TestParseFPS(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
		epsilon  float64
	}{
		{"30/1", 30, 0.001},
		{"60/1", 60, 0.001},
		{"120/1", 120, 0.001},
		{"24000/1001", 23.976, 0.01},
		{"30000/1001", 29.97, 0.01},
		{"30", 30, 0.001},
	}

	for _, tt := range tests {
		result := parseFPS(tt.input)
		if abs(result-tt.expected) > tt.epsilon {
			t.Errorf("parseFPS(%q) = %f, want %f ± %f", tt.input, result, tt.expected, tt.epsilon)
		}
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}