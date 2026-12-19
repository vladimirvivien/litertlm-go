package litertlm

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Part is one piece of multimodal input to GenerateMulti /
// GenerateMultiStream / GenerateMultiResponse / GenerateDataMulti /
// Chat.SendMulti. Construct via Text, Image, ImageWithMIME, ImageFromFile,
// Audio, AudioWithMIME, AudioFromFile, or VideoFrames.
type Part struct {
	kind        partKind
	text        string
	data        []byte
	mime        string
	videoFrames []VideoFrame
	videoFPS    *float64
}

type partKind int

const (
	partText partKind = iota
	partImage
	partAudio
	partVideo
)

type videoFrameKind int

const (
	videoFrameInvalid videoFrameKind = iota
	videoFrameBlob
	videoFramePath
	videoFramePixels
)

// VideoFrame is one caller-decoded frame passed to VideoFrames. Construct via
// VideoFrameImage, VideoFrameFile, or VideoFramePixels.
type VideoFrame struct {
	kind      videoFrameKind
	data      []byte
	path      string
	width     int
	height    int
	timestamp *float64
}

func cloneOptionalTimestamp(ts *float64) (*float64, error) {
	if ts == nil {
		return nil, nil
	}
	v := *ts
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return nil, fmt.Errorf("litertlm: video frame timestamp must be finite and >= 0 (got %v): %w", v, ErrInvalidArgument)
	}
	return new(v), nil
}

// VideoFrameImage constructs a VideoFrame from encoded image bytes (such as
// JPEG or PNG). timestamp is an optional presentation time in seconds.
func VideoFrameImage(data []byte, timestamp *float64) (VideoFrame, error) {
	if len(data) == 0 {
		return VideoFrame{}, fmt.Errorf("litertlm: VideoFrameImage: empty image bytes: %w", ErrInvalidArgument)
	}
	ts, err := cloneOptionalTimestamp(timestamp)
	if err != nil {
		return VideoFrame{}, err
	}
	return VideoFrame{
		kind:      videoFrameBlob,
		data:      slices.Clone(data),
		timestamp: ts,
	}, nil
}

// VideoFrameFile constructs a VideoFrame referencing an encoded image file path.
// timestamp is an optional presentation time in seconds.
func VideoFrameFile(path string, timestamp *float64) (VideoFrame, error) {
	if strings.TrimSpace(path) == "" {
		return VideoFrame{}, fmt.Errorf("litertlm: VideoFrameFile: empty path: %w", ErrInvalidArgument)
	}
	ts, err := cloneOptionalTimestamp(timestamp)
	if err != nil {
		return VideoFrame{}, err
	}
	return VideoFrame{
		kind:      videoFramePath,
		path:      path,
		timestamp: ts,
	}, nil
}

// VideoFramePixels constructs a VideoFrame from raw HWC uint8 RGB888 bytes
// (length must equal width*height*3). timestamp is an optional presentation
// time in seconds.
func VideoFramePixels(rgb []byte, width, height int, timestamp *float64) (VideoFrame, error) {
	if width <= 0 || height <= 0 {
		return VideoFrame{}, fmt.Errorf("litertlm: VideoFramePixels: width and height must be > 0 (got %dx%d): %w", width, height, ErrInvalidArgument)
	}
	if width > math.MaxInt/3 || height > math.MaxInt/(width*3) {
		return VideoFrame{}, fmt.Errorf("litertlm: VideoFramePixels: dimensions %dx%d overflow int: %w", width, height, ErrInvalidArgument)
	}
	wantLen := width * height * 3
	if len(rgb) != wantLen {
		return VideoFrame{}, fmt.Errorf("litertlm: VideoFramePixels: rgb length %d != %d (%dx%dx3): %w", len(rgb), wantLen, width, height, ErrInvalidArgument)
	}
	ts, err := cloneOptionalTimestamp(timestamp)
	if err != nil {
		return VideoFrame{}, err
	}
	return VideoFrame{
		kind:      videoFramePixels,
		data:      slices.Clone(rgb),
		width:     width,
		height:    height,
		timestamp: ts,
	}, nil
}

// VideoFrames constructs a multimodal video Part from caller-sampled frames in
// presentation order. fps is an optional sampling rate (> 0) used when frames
// omit timestamps.
func VideoFrames(frames []VideoFrame, fps *float64) (Part, error) {
	if len(frames) == 0 {
		return Part{}, fmt.Errorf("litertlm: VideoFrames: at least one frame required: %w", ErrInvalidArgument)
	}
	for i, f := range frames {
		if f.kind == videoFrameInvalid {
			return Part{}, fmt.Errorf("litertlm: VideoFrames: frame %d is uninitialized: %w", i, ErrInvalidArgument)
		}
	}
	var clonedFPS *float64
	if fps != nil {
		v := *fps
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return Part{}, fmt.Errorf("litertlm: VideoFrames: fps must be finite and > 0 (got %v): %w", v, ErrInvalidArgument)
		}
		clonedFPS = new(v)
	}
	return Part{
		kind:        partVideo,
		videoFrames: slices.Clone(frames),
		videoFPS:    clonedFPS,
	}, nil
}

// Text returns a text Part wrapping s.
func Text(s string) Part {
	return Part{kind: partText, text: s}
}

// Image returns an image Part wrapping b with no MIME metadata.
// Caller must treat b as read-only after constructing the Part.
func Image(b []byte) Part {
	return Part{kind: partImage, data: b}
}

// ImageWithMIME returns an image Part wrapping b with an explicit
// MIME type (e.g. "image/jpeg", "image/png", "image/webp").
// Caller must treat b as read-only after constructing the Part.
func ImageWithMIME(b []byte, mime string) Part {
	return Part{kind: partImage, data: b, mime: mime}
}

// ImageFromFile reads the file at path and returns an image Part.
// MIME is derived from the file extension.
func ImageFromFile(path string) (Part, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Part{}, fmt.Errorf("litertlm: ImageFromFile: %w", err)
	}
	return ImageWithMIME(b, mimeForExt(filepath.Ext(path), imageMimeByExt)), nil
}

// Audio returns an audio Part wrapping b with no MIME metadata.
// Caller must treat b as read-only after constructing the Part.
func Audio(b []byte) Part {
	return Part{kind: partAudio, data: b}
}

// AudioWithMIME returns an audio Part wrapping b with an explicit
// MIME type (e.g. "audio/wav", "audio/mpeg", "audio/ogg").
// Caller must treat b as read-only after constructing the Part.
func AudioWithMIME(b []byte, mime string) Part {
	return Part{kind: partAudio, data: b, mime: mime}
}

// AudioFromFile reads the file at path and returns an audio Part.
// MIME is derived from the file extension.
func AudioFromFile(path string) (Part, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Part{}, fmt.Errorf("litertlm: AudioFromFile: %w", err)
	}
	return AudioWithMIME(b, mimeForExt(filepath.Ext(path), audioMimeByExt)), nil
}

// MIME returns the MIME type recorded on the Part. Empty for text
// parts and for binary parts constructed without a MIME type.
func (p Part) MIME() string { return p.mime }

// TextContent returns the text payload of a text Part. Empty string
// when the Part holds image or audio bytes; use IsText to disambiguate.
func (p Part) TextContent() string {
	if p.kind == partText {
		return p.text
	}
	return ""
}

// IsText reports whether the Part holds text.
func (p Part) IsText() bool { return p.kind == partText }

// IsImage reports whether the Part holds image bytes.
func (p Part) IsImage() bool { return p.kind == partImage }

// IsAudio reports whether the Part holds audio bytes.
func (p Part) IsAudio() bool { return p.kind == partAudio }

// IsVideo reports whether the Part holds sampled video frames.
func (p Part) IsVideo() bool { return p.kind == partVideo }

var imageMimeByExt = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".bmp":  "image/bmp",
}

var audioMimeByExt = map[string]string{
	".wav":  "audio/wav",
	".mp3":  "audio/mpeg",
	".ogg":  "audio/ogg",
	".flac": "audio/flac",
	".m4a":  "audio/mp4",
	".aac":  "audio/aac",
}

func mimeForExt(ext string, table map[string]string) string {
	return table[strings.ToLower(ext)]
}

type (
	wireTextPart struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	wireBlobPart struct {
		Type string `json:"type"`
		Blob []byte `json:"blob"`
	}
	wireVideoFrame struct {
		Blob      []byte   `json:"blob,omitempty"`
		Path      string   `json:"path,omitempty"`
		Pixels    []byte   `json:"pixels,omitempty"`
		Width     int      `json:"width,omitempty"`
		Height    int      `json:"height,omitempty"`
		Timestamp *float64 `json:"timestamp,omitempty"`
	}
	wireVideoPart struct {
		Type   string           `json:"type"`
		Frames []wireVideoFrame `json:"frames"`
		FPS    *float64         `json:"fps,omitempty"`
	}
	wireUserMessage struct {
		Role    string `json:"role"`
		Content []any  `json:"content"`
	}
)

func renderPartsContent(parts []Part) ([]any, error) {
	content := make([]any, 0, len(parts))
	for _, p := range parts {
		switch p.kind {
		case partText:
			content = append(content, wireTextPart{Type: "text", Text: p.text})
		case partImage:
			data := p.data
			if data == nil {
				data = []byte{}
			}
			content = append(content, wireBlobPart{Type: "image", Blob: data})
		case partAudio:
			data := p.data
			if data == nil {
				data = []byte{}
			}
			content = append(content, wireBlobPart{Type: "audio", Blob: data})
		case partVideo:
			frames := make([]wireVideoFrame, len(p.videoFrames))
			for i, f := range p.videoFrames {
				switch f.kind {
				case videoFrameBlob:
					frames[i] = wireVideoFrame{Blob: f.data, Timestamp: f.timestamp}
				case videoFramePath:
					frames[i] = wireVideoFrame{Path: f.path, Timestamp: f.timestamp}
				case videoFramePixels:
					frames[i] = wireVideoFrame{Pixels: f.data, Width: f.width, Height: f.height, Timestamp: f.timestamp}
				default:
					return nil, fmt.Errorf("litertlm: invalid video frame kind %d", f.kind)
				}
			}
			content = append(content, wireVideoPart{Type: "video", Frames: frames, FPS: p.videoFPS})
		default:
			return nil, fmt.Errorf("litertlm: unsupported part kind %d", p.kind)
		}
	}
	return content, nil
}

func partsToConversationMessage(parts []Part) (string, error) {
	content, err := renderPartsContent(parts)
	if err != nil {
		return "", fmt.Errorf("litertlm: marshal multimodal message: %w", err)
	}
	b, err := json.Marshal(wireUserMessage{
		Role:    "user",
		Content: content,
	})
	if err != nil {
		return "", fmt.Errorf("litertlm: marshal multimodal message: %w", err)
	}
	return string(b), nil
}
