package litertlm

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestText(t *testing.T) {
	p := Text("hello")
	if !p.IsText() {
		t.Errorf("IsText() = false")
	}
	if p.text != "hello" {
		t.Errorf("text = %q, want hello", p.text)
	}
	if p.MIME() != "" {
		t.Errorf("MIME() = %q, want empty for text", p.MIME())
	}
}

func TestImage(t *testing.T) {
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	p := Image(jpeg)
	if !p.IsImage() {
		t.Errorf("IsImage() = false")
	}
	if !bytes.Equal(p.data, jpeg) {
		t.Errorf("data mismatch")
	}
	if p.MIME() != "" {
		t.Errorf("MIME() = %q, want empty for bare Image", p.MIME())
	}
}

func TestImageWithMIME(t *testing.T) {
	p := ImageWithMIME([]byte{0xFF}, "image/jpeg")
	if p.MIME() != "image/jpeg" {
		t.Errorf("MIME() = %q, want image/jpeg", p.MIME())
	}
}

func TestImageFromFile(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		ext      string
		wantMIME string
	}{
		{".jpg", "image/jpeg"},
		{".JPG", "image/jpeg"},
		{".png", "image/png"},
		{".webp", "image/webp"},
		{".xyz", ""}, // unknown — empty mime, bytes still wrapped
	}
	for _, tc := range cases {
		t.Run(tc.ext, func(t *testing.T) {
			path := filepath.Join(dir, "fixture"+tc.ext)
			payload := []byte{0xAB, 0xCD, 0xEF}
			if err := os.WriteFile(path, payload, 0o600); err != nil {
				t.Fatalf("write: %v", err)
			}
			p, err := ImageFromFile(path)
			if err != nil {
				t.Fatalf("ImageFromFile: %v", err)
			}
			if p.MIME() != tc.wantMIME {
				t.Errorf("MIME() = %q, want %q", p.MIME(), tc.wantMIME)
			}
			if !bytes.Equal(p.data, payload) {
				t.Errorf("payload mismatch")
			}
		})
	}
}

func TestImageFromFile_NotFound(t *testing.T) {
	_, err := ImageFromFile("/nonexistent/path/no.jpg")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAudio(t *testing.T) {
	wav := []byte("RIFF\x00\x00\x00\x00WAVE")
	p := Audio(wav)
	if !p.IsAudio() {
		t.Errorf("IsAudio() = false")
	}
	if !bytes.Equal(p.data, wav) {
		t.Errorf("data mismatch")
	}
}

func TestAudioFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(path, []byte("riff"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	p, err := AudioFromFile(path)
	if err != nil {
		t.Fatalf("AudioFromFile: %v", err)
	}
	if p.MIME() != "audio/wav" {
		t.Errorf("MIME() = %q, want audio/wav", p.MIME())
	}
}

func TestVideoFrames_ValidSerializationAndDefensiveCopy(t *testing.T) {
	ts0 := 0.0
	ts1 := 1.5
	rawBlob := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	rawRGB := []byte{255, 0, 0, 0, 255, 0}

	fBlob, err := VideoFrameImage(rawBlob, &ts0)
	if err != nil {
		t.Fatalf("VideoFrameImage: %v", err)
	}
	fPath, err := VideoFrameFile("/tmp/frame.jpg", nil)
	if err != nil {
		t.Fatalf("VideoFrameFile: %v", err)
	}
	fPixels, err := VideoFramePixels(rawRGB, 2, 1, &ts1)
	if err != nil {
		t.Fatalf("VideoFramePixels: %v", err)
	}

	// Mutate caller inputs after construction to confirm defensive copies.
	rawBlob[0] = 0x00
	rawRGB[0] = 0x00
	ts0 = 99.0
	ts1 = 99.0

	fps := 2.5
	frames := []VideoFrame{fBlob, fPath, fPixels}
	part, err := VideoFrames(frames, &fps)
	if err != nil {
		t.Fatalf("VideoFrames: %v", err)
	}
	if !part.IsVideo() || part.IsText() || part.IsImage() || part.IsAudio() {
		t.Fatalf("unexpected Part kind predicates for VideoFrames")
	}
	frames[0] = VideoFrame{}
	fps = 100.0

	msgJSON, err := partsToConversationMessage([]Part{part, Text("Summarize.")})
	if err != nil {
		t.Fatalf("partsToConversationMessage: %v", err)
	}
	var env struct {
		Role    string           `json:"role"`
		Content []map[string]any `json:"content"`
	}
	if unmarshalErr := json.Unmarshal([]byte(msgJSON), &env); unmarshalErr != nil {
		t.Fatalf("unmarshal: %v", unmarshalErr)
	}
	if env.Role != "user" || len(env.Content) != 2 {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	video := env.Content[0]
	if video["type"] != "video" || video["fps"] != 2.5 {
		t.Fatalf("video header = %+v", video)
	}
	wireFrames, ok := video["frames"].([]any)
	if !ok || len(wireFrames) != 3 {
		t.Fatalf("frames = %+v", video["frames"])
	}
	w0 := wireFrames[0].(map[string]any)
	wantBlob := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xE0})
	if w0["blob"] != wantBlob || w0["timestamp"] != float64(0) {
		t.Errorf("frame 0 = %+v", w0)
	}
	w1 := wireFrames[1].(map[string]any)
	if w1["path"] != "/tmp/frame.jpg" {
		t.Errorf("frame 1 = %+v", w1)
	}
	if _, hasTS := w1["timestamp"]; hasTS {
		t.Errorf("frame 1 should omit unset timestamp: %+v", w1)
	}
	w2 := wireFrames[2].(map[string]any)
	wantRGB := base64.StdEncoding.EncodeToString([]byte{255, 0, 0, 0, 255, 0})
	if w2["pixels"] != wantRGB || w2["width"] != float64(2) || w2["height"] != float64(1) || w2["timestamp"] != 1.5 {
		t.Errorf("frame 2 = %+v", w2)
	}

	// Omitted fps should be absent from JSON output.
	partNoFPS, err := VideoFrames([]VideoFrame{fPath}, nil)
	if err != nil {
		t.Fatalf("VideoFrames(nil fps): %v", err)
	}
	rawNoFPS, err := renderPartsContent([]Part{partNoFPS})
	if err != nil {
		t.Fatalf("renderPartsContent: %v", err)
	}
	b, _ := json.Marshal(rawNoFPS[0])
	var noFPSMap map[string]any
	_ = json.Unmarshal(b, &noFPSMap)
	if _, hasFPS := noFPSMap["fps"]; hasFPS {
		t.Errorf("fps should be omitted when nil: %s", b)
	}
}

func TestVideoFrames_ValidationErrors(t *testing.T) {
	neg := -0.1
	nan := math.NaN()
	inf := math.Inf(1)
	zero := 0.0

	cases := []struct {
		name string
		fn   func() error
	}{
		{"image empty", func() error { _, e := VideoFrameImage(nil, nil); return e }},
		{"image neg ts", func() error { _, e := VideoFrameImage([]byte{1}, &neg); return e }},
		{"image nan ts", func() error { _, e := VideoFrameImage([]byte{1}, &nan); return e }},
		{"image inf ts", func() error { _, e := VideoFrameImage([]byte{1}, &inf); return e }},
		{"file empty", func() error { _, e := VideoFrameFile("   ", nil); return e }},
		{"pixels zero w", func() error { _, e := VideoFramePixels(nil, 0, 1, nil); return e }},
		{"pixels neg h", func() error { _, e := VideoFramePixels(nil, 1, -1, nil); return e }},
		{"pixels overflow", func() error { _, e := VideoFramePixels(nil, math.MaxInt/2, 2, nil); return e }},
		{"pixels short buf", func() error { _, e := VideoFramePixels([]byte{1, 2}, 1, 1, nil); return e }},
		{"empty frames", func() error { _, e := VideoFrames(nil, nil); return e }},
		{"zero frame", func() error { _, e := VideoFrames([]VideoFrame{{}}, nil); return e }},
		{"fps zero", func() error {
			f, _ := VideoFrameFile("/a.jpg", nil)
			_, e := VideoFrames([]VideoFrame{f}, &zero)
			return e
		}},
		{"fps neg", func() error {
			f, _ := VideoFrameFile("/a.jpg", nil)
			_, e := VideoFrames([]VideoFrame{f}, &neg)
			return e
		}},
		{"fps nan", func() error {
			f, _ := VideoFrameFile("/a.jpg", nil)
			_, e := VideoFrames([]VideoFrame{f}, &nan)
			return e
		}},
		{"fps inf", func() error {
			f, _ := VideoFrameFile("/a.jpg", nil)
			_, e := VideoFrames([]VideoFrame{f}, &inf)
			return e
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.fn(); !errors.Is(err, ErrInvalidArgument) {
				t.Errorf("%s err = %v, want ErrInvalidArgument", tc.name, err)
			}
		})
	}
}

func BenchmarkRenderPartsContent(b *testing.B) {
	parts := []Part{
		Text("Describe this image and audio clip."),
		Image([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}),
		Audio([]byte("RIFF\x00\x00\x00\x00WAVEfmt ")),
	}
	b.ReportAllocs()
	for b.Loop() {
		out, err := renderPartsContent(parts)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) != len(parts) {
			b.Fatalf("len = %d", len(out))
		}
	}
}
