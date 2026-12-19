// Package libfetch automates downloading and staging the native LiteRT-LM
// shared libraries for litertlm-go at runtime.
//
// Libraries are cached in <user cache dir>/litertlm-go/lib/<version>/<platform>.
// Fetch is idempotent: existing unified libraries are reused without re-downloading.
package libfetch

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vladimirvivien/litertlm-go/pkg/loader"
)

// DefaultVersion is the default upstream LiteRT-LM prebuilt release version.
const DefaultVersion = "v0.21.0"

// LatestVersion is the latest upstream LiteRT-LM release targeted by this package.
const LatestVersion = "v0.21.0"

// DefaultVersionFor returns the default upstream LiteRT-LM prebuilt release
// version for the normalized platform identifier (e.g. "macos_arm64",
// "linux_x86_64", "windows_x86_64", "windows_arm64").
//
// Upstream v0.21.0+ distributes unified C API 1.2.0 prebuilt libraries across
// Linux, Windows (x86_64 and arm64), macOS, and Android.
func DefaultVersionFor(string) string {
	return DefaultVersion
}

var (
	githubReleaseURL = "https://github.com/google-ai-edge/LiteRT-LM/releases/download"
	rawPrebuiltURL   = "https://raw.githubusercontent.com/google-ai-edge/LiteRT-LM"
)

var (
	dxcURL    = "https://github.com/microsoft/DirectXShaderCompiler/releases/download/v1.9.2602.24/dxc_2026_05_27.zip"
	dxcSHA256 = "cf658aacf070d3045e31b8f1f8a696c2945f37c1095019481ef7c513368db3b4"
)

var lfsPrefix = []byte("version https://git-lfs.github.com/spec/v1")

type config struct {
	version    string
	dir        string
	platform   string
	backend    string
	httpClient *http.Client
	logf       func(format string, args ...any)
}

// Option configures Fetch.
type Option func(*config)

// WithVersion sets the target LiteRT-LM release version (e.g. "v0.21.0", "v0.20.1", "v0.19.1").
func WithVersion(v string) Option { return func(c *config) { c.version = v } }

// WithDir sets the target download destination directory.
func WithDir(dir string) Option { return func(c *config) { c.dir = dir } }

// WithPlatform overrides the target platform string (e.g. "windows_x86_64", "windows_arm64", "linux_x86_64").
func WithPlatform(p string) Option { return func(c *config) { c.platform = p } }

// WithBackend specifies the backend requirements ("cpu", "gpu", "apple", "metal").
// Omitting WithBackend stages dependencies for both CPU and GPU backends
// (including DirectX Shader Compiler on Windows); passing WithBackend("cpu")
// skips Windows DXC staging.
func WithBackend(b string) Option { return func(c *config) { c.backend = b } }

// WithLogf configures logging callback for download progress.
func WithLogf(f func(format string, args ...any)) Option {
	return func(c *config) { c.logf = f }
}

// WithHTTPClient configures the HTTP client used for library downloads.
func WithHTTPClient(client *http.Client) Option {
	return func(c *config) {
		if client != nil {
			c.httpClient = client
		}
	}
}

// PlatformFor maps Go OS (e.g. "darwin", "linux", "windows") and architecture
// (e.g. "arm64", "amd64") to the prebuilt distribution platform identifier.
func PlatformFor(goos, goarch string) (string, error) {
	goos = cmp.Or(goos, runtime.GOOS)
	goarch = cmp.Or(goarch, runtime.GOARCH)
	switch strings.ToLower(goos) + "/" + strings.ToLower(goarch) {
	case "windows/amd64", "windows/x86_64":
		return "windows_x86_64", nil
	case "windows/arm64", "windows/aarch64":
		return "windows_arm64", nil
	case "linux/amd64", "linux/x86_64":
		return "linux_x86_64", nil
	case "linux/arm64", "linux/aarch64":
		return "linux_arm64", nil
	case "darwin/arm64", "darwin/aarch64":
		return "macos_arm64", nil
	case "darwin/amd64", "darwin/x86_64":
		return "macos_x86_64", nil
	case "android/arm64", "android/aarch64":
		return "android_arm64", nil
	case "android/amd64", "android/x86_64":
		return "android_x86_64", nil
	default:
		return "", fmt.Errorf("libfetch: unsupported OS/arch %s/%s", goos, goarch)
	}
}

// Platform returns the normalized platform identifier for the current runtime.
func Platform() (string, error) {
	return PlatformFor(runtime.GOOS, runtime.GOARCH)
}

// DefaultDir returns the local cache directory for the given version and current platform.
// An empty version selects DefaultVersionFor the current platform.
func DefaultDir(version string) (string, error) {
	p, err := Platform()
	if err != nil {
		return "", err
	}
	return defaultDirFor(version, p)
}

func defaultDirFor(version, platform string) (string, error) {
	version = cmp.Or(version, DefaultVersionFor(platform))
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("libfetch: resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "litertlm-go", "lib", version, platform), nil
}

// Fetch verifies and downloads the required shared libraries into the destination directory.
func Fetch(ctx context.Context, opts ...Option) (string, error) {
	c := config{
		httpClient: http.DefaultClient,
		logf:       func(string, ...any) {},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	if c.logf == nil {
		c.logf = func(string, ...any) {}
	}
	if c.httpClient == nil {
		c.httpClient = http.DefaultClient
	}
	c.backend = strings.ToLower(strings.TrimSpace(c.backend))

	if c.platform == "" {
		p, err := Platform()
		if err != nil {
			return "", err
		}
		c.platform = p
	}
	c.version = cmp.Or(c.version, DefaultVersionFor(c.platform))

	if c.dir == "" {
		d, err := defaultDirFor(c.version, c.platform)
		if err != nil {
			return "", err
		}
		c.dir = d
	}

	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return "", fmt.Errorf("libfetch: create cache dir: %w", err)
	}

	if mainLib := findMainLib(c.dir, c.platform); mainLib != "" {
		c.logf("%s: already present", mainLib)
	} else {
		if err := fetchFromGitHubRelease(ctx, &c); err != nil {
			c.logf("github release fetch error (%v), attempting raw prebuilt assets", err)
			if errRaw := fetchRawPrebuiltAssets(ctx, &c); errRaw != nil {
				return "", fmt.Errorf("libfetch: download prebuilts for %s (%s): %w (fallback: %w); if this release has not published cross-platform C API archives yet, use v0.19.1 or build //c:litert-lm from source", c.version, c.platform, err, errRaw)
			}
		}
	}

	// Fetch Windows DirectX Shader Compiler unless explicitly targeting CPU-only.
	if (c.platform == "windows_x86_64" || c.platform == "windows_arm64") && (c.backend == "gpu" || c.backend == "") {
		if err := fetchDXC(ctx, &c); err != nil {
			return "", fmt.Errorf("libfetch: fetch DXC: %w", err)
		}
	}

	// Skip copying legacy auxiliary DLLs into a directory that already holds the unified C API 1.0+ library.
	if !hasUnifiedLib(c.dir, c.platform) {
		populateFromLocalStaging(&c)
	}

	return c.dir, nil
}

func unifiedLibFilename(platform string) string {
	switch platform {
	case "windows_x86_64", "windows_arm64":
		return "litert-lm.dll"
	case "macos_arm64", "macos_x86_64":
		return "liblitert-lm.dylib"
	case "linux_x86_64", "linux_arm64", "android_arm64", "android_x86_64":
		return "liblitert-lm.so"
	default:
		return ""
	}
}

func hasUnifiedLib(dir, platform string) bool {
	return fileNonEmpty(dir, unifiedLibFilename(platform))
}

func findMainLib(dir, platform string) string {
	if unified := unifiedLibFilename(platform); fileNonEmpty(dir, unified) {
		return unified
	}
	var legacy []string
	switch platform {
	case "windows_x86_64", "windows_arm64":
		legacy = []string{"litertlm_c.dll", "litertlm_c_cpu.dll"}
	case "macos_arm64", "macos_x86_64":
		legacy = []string{"libCLiteRTLM_mac.dylib", "libCLiteRTLM.dylib", "liblitertlm_c.dylib", "liblitertlm_c_cpu.dylib"}
	case "linux_x86_64", "linux_arm64", "android_arm64", "android_x86_64":
		legacy = []string{"liblitertlm_c.so", "liblitertlm_c_cpu.so"}
	}
	for _, name := range legacy {
		if fileNonEmpty(dir, name) {
			return name
		}
	}
	return ""
}

func hasMainLib(dir, platform string) bool {
	return findMainLib(dir, platform) != ""
}

func fileNonEmpty(dir, name string) bool {
	if name == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, name))
	return err == nil && !info.IsDir() && info.Size() > 512
}

var knownLiteRTLibPrefixes = []string{
	"litert-lm.",
	"liblitert-lm.",
	"litertlm_c.",
	"litertlm_c_cpu.",
	"liblitertlm_c",
	"libclitertlm",
	"liblitert",
	"litert",
	"libgemmamodelconstraintprovider",
	"gemmamodelconstraintprovider",
	"libwebgpu_dawn",
	"webgpu_dawn",
}

func isKnownLiteRTLib(platform, name string) bool {
	if !isLibraryForPlatform(platform, name) {
		return false
	}
	lower := strings.ToLower(name)
	if lower == "dxcompiler.dll" || lower == "dxil.dll" {
		return platform == "windows_x86_64" || platform == "windows_arm64"
	}
	for _, prefix := range knownLiteRTLibPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func expandHomePrefix(p string) string {
	if !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	return filepath.Join(home, p[2:])
}

func populateFromLocalStaging(c *config) {
	hostPlatform, err := Platform()
	if err != nil || c.platform != hostPlatform {
		return
	}

	var candidateDirs []string
	if env := os.Getenv(loader.EnvVar); env != "" {
		candidateDirs = append(candidateDirs, env)
	}
	candidateDirs = append(candidateDirs, loader.DefaultPaths()...)

	for _, dir := range candidateDirs {
		dirExpanded := expandHomePrefix(dir)
		entries, err := os.ReadDir(dirExpanded)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !isKnownLiteRTLib(c.platform, name) {
				continue
			}
			dst := filepath.Join(c.dir, name)
			if _, statErr := os.Stat(dst); statErr == nil {
				continue
			}
			info, infoErr := entry.Info()
			if infoErr != nil || info.Size() <= 512 {
				continue
			}
			f, openErr := os.Open(filepath.Join(dirExpanded, name))
			if openErr != nil {
				continue
			}
			_ = writeReaderAtomic(dst, f)
			_ = f.Close()
		}
	}
}

func fetchFromGitHubRelease(ctx context.Context, c *config) error {
	trimmedVer := strings.TrimPrefix(c.version, "v")
	var candidateURLs []string
	if c.platform == "macos_x86_64" {
		// Intel macOS slices live only in the universal XCFramework zip, so try
		// it first instead of downloading the large multi-platform C API archive.
		candidateURLs = append(candidateURLs,
			fmt.Sprintf("%s/%s/CLiteRTLM_mac.xcframework.zip", githubReleaseURL, c.version),
			fmt.Sprintf("%s/%s/CLiteRTLM.xcframework.zip", githubReleaseURL, c.version),
		)
	}
	candidateURLs = append(candidateURLs,
		fmt.Sprintf("%s/%s/litert_lm_c_api-1.2.0.zip", githubReleaseURL, c.version),
		fmt.Sprintf("%s/%s/litert_lm_c_api-1.1.0.zip", githubReleaseURL, c.version),
		fmt.Sprintf("%s/%s/litert_lm_c_api-1.0.0.zip", githubReleaseURL, c.version),
		fmt.Sprintf("%s/%s/litert_lm_c_api-%s.zip", githubReleaseURL, c.version, trimmedVer),
	)

	switch c.platform {
	case "macos_arm64":
		candidateURLs = append(candidateURLs,
			fmt.Sprintf("%s/%s/CLiteRTLM_mac.xcframework.zip", githubReleaseURL, c.version),
			fmt.Sprintf("%s/%s/CLiteRTLM.xcframework.zip", githubReleaseURL, c.version),
		)
	case "windows_x86_64":
		candidateURLs = append(candidateURLs,
			fmt.Sprintf("%s/%s/litertlm-c-%s-windows-x86_64.zip", githubReleaseURL, c.version, c.version),
			fmt.Sprintf("%s/%s/litertlm-windows-x86_64-%s.zip", githubReleaseURL, c.version, c.version),
		)
	case "windows_arm64":
		candidateURLs = append(candidateURLs,
			fmt.Sprintf("%s/%s/litertlm-c-%s-windows-arm64.zip", githubReleaseURL, c.version, c.version),
			fmt.Sprintf("%s/%s/litertlm-windows-arm64-%s.zip", githubReleaseURL, c.version, c.version),
		)
	case "linux_x86_64":
		candidateURLs = append(candidateURLs,
			fmt.Sprintf("%s/%s/litertlm-c-%s-linux-x86_64.tar.gz", githubReleaseURL, c.version, c.version),
			fmt.Sprintf("%s/%s/litertlm-linux-x86_64-%s.tar.gz", githubReleaseURL, c.version, c.version),
		)
	case "linux_arm64":
		candidateURLs = append(candidateURLs,
			fmt.Sprintf("%s/%s/litertlm-c-%s-linux-arm64.tar.gz", githubReleaseURL, c.version, c.version),
			fmt.Sprintf("%s/%s/litertlm-linux-arm64-%s.tar.gz", githubReleaseURL, c.version, c.version),
		)
	}

	var lastErr error
	for _, archiveURL := range candidateURLs {
		if err := ctx.Err(); err != nil {
			return err
		}
		stageDir, err := os.MkdirTemp(c.dir, ".libfetch-stage-*")
		if err != nil {
			return fmt.Errorf("create staging dir: %w", err)
		}
		staged := *c
		staged.dir = stageDir

		var fetchErr error
		if strings.HasSuffix(archiveURL, ".zip") {
			fetchErr = fetchAndExtractZip(ctx, &staged, archiveURL)
		} else {
			fetchErr = fetchAndExtractTarGz(ctx, &staged, archiveURL)
		}
		if fetchErr != nil {
			_ = os.RemoveAll(stageDir)
			lastErr = fetchErr
			continue
		}
		if !hasMainLib(stageDir, c.platform) {
			_ = os.RemoveAll(stageDir)
			lastErr = fmt.Errorf("archive %s did not contain a LiteRT-LM C API shared library for %s", archiveURL, c.platform)
			continue
		}
		if err := promoteStagedFiles(stageDir, c.dir); err != nil {
			_ = os.RemoveAll(stageDir)
			return err
		}
		_ = os.RemoveAll(stageDir)
		return nil
	}

	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("no valid release asset found for platform %s", c.platform)
}

func promoteStagedFiles(stageDir, destDir string) error {
	entries, err := os.ReadDir(stageDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		src := filepath.Join(stageDir, entry.Name())
		dst := filepath.Join(destDir, entry.Name())
		if err := os.Rename(src, dst); err != nil {
			return fmt.Errorf("promote %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func fetchRawPrebuiltAssets(ctx context.Context, c *config) error {
	files := prebuiltFilesForPlatform(c.platform, c.backend)
	if len(files) == 0 {
		return fmt.Errorf("no prebuilt files declared for platform %s", c.platform)
	}

	for _, filename := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if fileNonEmpty(c.dir, filename) {
			c.logf("%s: already present", filename)
			continue
		}
		dst := filepath.Join(c.dir, filename)
		url := fmt.Sprintf("%s/%s/prebuilt/%s/%s", rawPrebuiltURL, c.version, c.platform, filename)
		c.logf("%s: downloading from %s", filename, url)
		if err := downloadFileAtomic(ctx, c, url, dst); err != nil {
			return err
		}
	}
	return nil
}

func downloadFileAtomic(ctx context.Context, c *config, url, dst string) error {
	resp, err := openHTTP(ctx, c, url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return writeReaderAtomic(dst, resp.Body)
}

func prebuiltFilesForPlatform(platform, backend string) []string {
	switch platform {
	case "windows_x86_64":
		base := []string{
			"libLiteRt.dll",
			"libGemmaModelConstraintProvider.dll",
		}
		if backend == "cpu" {
			base = append(base, "litertlm_c_cpu.dll")
		} else {
			base = append(base, "litertlm_c.dll", "libLiteRtWebGpuAccelerator.dll", "libLiteRtTopKWebGpuSampler.dll", "libwebgpu_dawn.dll")
		}
		return base
	case "linux_x86_64":
		base := []string{
			"libLiteRt.so",
			"libGemmaModelConstraintProvider.so",
		}
		if backend == "cpu" {
			base = append(base, "liblitertlm_c_cpu.so")
		} else {
			base = append(base, "liblitertlm_c.so", "libLiteRtWebGpuAccelerator.so", "libLiteRtTopKWebGpuSampler.so")
		}
		return base
	case "linux_arm64":
		return []string{
			"libLiteRt.so",
			"libGemmaModelConstraintProvider.so",
			"liblitertlm_c_cpu.so",
		}
	case "macos_arm64", "macos_x86_64":
		return []string{
			"libLiteRt.dylib",
			"libGemmaModelConstraintProvider.dylib",
			"libLiteRtMetalAccelerator.dylib",
			"libLiteRtTopKMetalSampler.dylib",
			"liblitertlm_c.dylib",
			"liblitertlm_c_cpu.dylib",
		}
	default:
		return nil
	}
}

func isLibraryForPlatform(platform, name string) bool {
	ext := strings.ToLower(path.Ext(name))
	switch platform {
	case "windows_x86_64", "windows_arm64":
		return ext == ".dll"
	case "macos_arm64", "macos_x86_64":
		return ext == ".dylib"
	case "linux_x86_64", "linux_arm64", "android_arm64", "android_x86_64":
		return ext == ".so" || strings.Contains(name, ".so.")
	default:
		return ext == ".so" || ext == ".dylib" || ext == ".dll"
	}
}

func archiveEntryMatchesPlatform(platform, entryName string) (string, bool) {
	norm := strings.ReplaceAll(entryName, "\\", "/")
	for strings.HasPrefix(norm, "./") {
		norm = strings.TrimPrefix(norm, "./")
	}
	if strings.Contains(norm, "..") {
		for seg := range strings.SplitSeq(norm, "/") {
			if seg == ".." {
				return "", false
			}
		}
	}

	if rest, ok := strings.CutPrefix(norm, "lib/"); ok {
		if !strings.HasPrefix(rest, platform+"/") {
			return "", false
		}
	} else if _, rest, ok := strings.Cut(norm, "/lib/"); ok {
		if !strings.HasPrefix(rest, platform+"/") {
			return "", false
		}
	}

	if _, afterXCF, ok := strings.Cut(norm, ".xcframework/"); ok {
		sliceName, _, hasSub := strings.Cut(afterXCF, "/")
		if !hasSub || !xcframeworkSliceMatchesPlatform(platform, sliceName) {
			return "", false
		}
	}

	base := path.Base(norm)
	if base == "" || base == "." || base == ".." || !isLibraryForPlatform(platform, base) {
		return "", false
	}
	if (platform == "macos_arm64" || platform == "macos_x86_64") &&
		(base == "libCLiteRTLM_mac.dylib" || base == "libCLiteRTLM.dylib") {
		return "liblitert-lm.dylib", true
	}
	return base, true
}

func xcframeworkSliceMatchesPlatform(platform, sliceName string) bool {
	switch platform {
	case "macos_arm64":
		return sliceName == "macos-arm64_x86_64" || sliceName == "macos-arm64"
	case "macos_x86_64":
		return sliceName == "macos-arm64_x86_64" || sliceName == "macos-x86_64"
	default:
		return false
	}
}

func withDownloadedZip(ctx context.Context, c *config, url, expectedSHA256 string, fn func(*zip.Reader) error) error {
	tmpZip, sumHex, err := downloadToTempFile(ctx, c, url, c.dir, expectedSHA256 != "")
	if err != nil {
		return err
	}
	if expectedSHA256 != "" && !strings.EqualFold(sumHex, expectedSHA256) {
		_ = os.Remove(tmpZip)
		return fmt.Errorf("libfetch: sha256 mismatch for %s", url)
	}
	zr, err := zip.OpenReader(tmpZip)
	if err != nil {
		_ = os.Remove(tmpZip)
		return fmt.Errorf("open zip: %w", err)
	}
	// Close zip reader before removing temp file (required on Windows).
	defer func() {
		_ = zr.Close()
		_ = os.Remove(tmpZip)
	}()
	return fn(&zr.Reader)
}

func fetchAndExtractZip(ctx context.Context, c *config, url string) error {
	c.logf("fetching archive %s", url)
	return withDownloadedZip(ctx, c, url, "", func(zr *zip.Reader) error {
		extracted := 0
		for _, f := range zr.File {
			if !f.Mode().IsRegular() {
				continue
			}
			base, ok := archiveEntryMatchesPlatform(c.platform, f.Name)
			if !ok {
				continue
			}
			if err := extractZipEntry(filepath.Join(c.dir, base), f); err != nil {
				return err
			}
			extracted++
		}
		if extracted == 0 {
			return fmt.Errorf("no matching library files found in archive %s", url)
		}
		return nil
	})
}

func extractZipEntry(dst string, f *zip.File) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	return writeReaderAtomic(dst, rc)
}

func fetchAndExtractTarGz(ctx context.Context, c *config, url string) error {
	c.logf("fetching archive %s", url)
	resp, err := openHTTP(ctx, c, url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	gzr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("open gzip: %w", err)
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(gzr)
	extracted := 0
	for {
		header, nextErr := tr.Next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			return nextErr
		}
		if header.Typeflag == tar.TypeReg {
			base, ok := archiveEntryMatchesPlatform(c.platform, header.Name)
			if !ok {
				continue
			}
			if err = writeReaderAtomic(filepath.Join(c.dir, base), tr); err != nil {
				return err
			}
			extracted++
		}
	}
	if extracted == 0 {
		return fmt.Errorf("no matching library files found in archive %s", url)
	}
	return nil
}

func fetchDXC(ctx context.Context, c *config) error {
	need := []string{"dxcompiler.dll", "dxil.dll"}
	missing := false
	for _, n := range need {
		if !fileNonEmpty(c.dir, n) {
			missing = true
		}
	}
	if !missing {
		c.logf("dxc: up to date")
		return nil
	}
	c.logf("dxc: downloading %s", dxcURL)
	dxcArchDir := "bin/x64/"
	if c.platform == "windows_arm64" {
		dxcArchDir = "bin/arm64/"
	}
	return withDownloadedZip(ctx, c, dxcURL, dxcSHA256, func(zr *zip.Reader) error {
		for _, n := range need {
			entry := dxcArchDir + n
			zf, openErr := zr.Open(entry)
			if openErr != nil {
				return fmt.Errorf("libfetch: dxc zip missing %s: %w", entry, openErr)
			}
			writeErr := writeReaderAtomic(filepath.Join(c.dir, n), zf)
			_ = zf.Close()
			if writeErr != nil {
				return writeErr
			}
		}
		return nil
	})
}

func openHTTP(ctx context.Context, c *config, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := http.DefaultClient
	if c != nil && c.httpClient != nil {
		client = c.httpClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

func downloadToTempFile(ctx context.Context, c *config, url, dir string, verifyHash bool) (tmpPath, sumHex string, err error) {
	resp, err := openHTTP(ctx, c, url)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()

	tmp, err := os.CreateTemp(dir, "libfetch-archive-*.tmp")
	if err != nil {
		return "", "", err
	}
	tmpPath = tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			if tmp != nil {
				_ = tmp.Close()
			}
			_ = os.Remove(tmpPath)
		}
	}()

	bw := bufio.NewWriterSize(tmp, 256*1024)
	var dst io.Writer = bw
	var h hash.Hash
	if verifyHash {
		h = sha256.New()
		dst = io.MultiWriter(bw, h)
	}
	if _, err = io.Copy(dst, resp.Body); err != nil {
		return "", "", err
	}
	if err = bw.Flush(); err != nil {
		return "", "", err
	}
	if err = tmp.Close(); err != nil {
		tmp = nil
		return "", "", err
	}
	tmp = nil
	cleanup = false
	if h != nil {
		sumHex = hex.EncodeToString(h.Sum(nil))
	}
	return tmpPath, sumHex, nil
}

func writeReaderAtomic(dst string, r io.Reader) error {
	head := make([]byte, len(lfsPrefix))
	n, err := io.ReadFull(r, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	head = head[:n]
	if bytes.Equal(head, lfsPrefix) {
		return fmt.Errorf("refusing to write Git LFS pointer for binary %s", filepath.Base(dst))
	}

	tmp, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if tmp != nil {
			_ = tmp.Close()
		}
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	bw := bufio.NewWriterSize(tmp, 256*1024)
	if len(head) > 0 {
		if _, err = bw.Write(head); err != nil {
			return err
		}
	}
	if _, err = io.Copy(bw, r); err != nil {
		return err
	}
	if err = bw.Flush(); err != nil {
		return err
	}
	if err = tmp.Chmod(0o755); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		tmp = nil
		return err
	}
	tmp = nil
	if err = os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}
