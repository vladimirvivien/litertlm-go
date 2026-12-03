package litertlm

import (
	"context"
	"fmt"

	"github.com/vladimirvivien/litertlm-go/pkg/libfetch"
)

// FetchLib downloads and caches the LiteRT-LM prebuilt shared libraries
// for the given OS (e.g. "darwin", "linux", "windows"), arch (e.g. "arm64",
// "amd64"), and release version (e.g. "v0.20.0", "v0.19.1").
//
// Empty goos/goarch values default to runtime.GOOS/runtime.GOARCH; an empty
// version selects libfetch.DefaultVersionFor for the resolved platform
// (v0.20.0 on macOS, v0.19.1 on Linux, Windows, and Android).
func FetchLib(ctx context.Context, goos, goarch, version string) (string, error) {
	targetPlatform, err := libfetch.PlatformFor(goos, goarch)
	if err != nil {
		return "", fmt.Errorf("litertlm: FetchLib: %w", err)
	}

	opts := []libfetch.Option{libfetch.WithPlatform(targetPlatform)}
	if version != "" {
		opts = append(opts, libfetch.WithVersion(version))
	}

	dir, err := libfetch.Fetch(ctx, opts...)
	if err != nil {
		return "", fmt.Errorf("litertlm: FetchLib: %w", err)
	}

	return dir, nil
}
