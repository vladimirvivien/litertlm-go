# video-frames

Demonstrates sending caller-sampled video frames (`litertlm.VideoFrameFile`, `litertlm.VideoFramePixels`, and `litertlm.VideoFrames`) to a video-capable `.litertlm` model via `Chat.SendMulti`.

LiteRT-LM does not decode video containers directly. Decode and sample frames in your application, then pass them as image bytes (`VideoFrameImage`), image file paths (`VideoFrameFile`), or raw HWC uint8 RGB888 pixels (`VideoFramePixels`).

## Usage

```bash
go run ./examples/video-frames \
  -get-lib v0.21.0 \
  -get-model <video-capable-model-id> \
  -frames ./frame1.jpg,./frame2.jpg \
  -fps 2 \
  -prompt "Describe what changes across these frames."
```

Omit `-frames` to send two synthetic 16x16 RGB888 frames (red, then blue):

```bash
go run ./examples/video-frames \
  -get-lib v0.21.0 \
  -model /path/to/video-model.litertlm
```

## Flags

- `-lib` / `-get-lib`: Directory holding LiteRT-LM shared libraries or version to fetch (defaults to `LITERTLM_LIB`).
- `-model` / `-get-model`: Local `.litertlm` video-capable model path or Hugging Face identifier (defaults to `LITERTLM_MODEL`).
- `-backend`: Inference backend (`cpu` or `gpu`, default `cpu`).
- `-frames`: Comma-separated list of decoded frame image paths.
- `-fps`: Sampling rate in frames per second for frames without explicit timestamps (default `2.0`).
- `-prompt`: Instruction text sent alongside the frames.
- `-max-tokens`: Engine token budget (default `4096`).
