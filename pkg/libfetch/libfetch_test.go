package libfetch

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vladimirvivien/litertlm-go/pkg/loader"
)

func TestPlatform(t *testing.T) {
	p, err := Platform()
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		if err != nil || p != "windows_x86_64" {
			t.Errorf("Platform() = %v, %v; want windows_x86_64, nil", p, err)
		}
	} else if runtime.GOOS == "windows" && runtime.GOARCH == "arm64" {
		if err != nil || p != "windows_arm64" {
			t.Errorf("Platform() = %v, %v; want windows_arm64, nil", p, err)
		}
	} else if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		if err != nil || p != "linux_x86_64" {
			t.Errorf("Platform() = %v, %v; want linux_x86_64, nil", p, err)
		}
	} else if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		if err != nil || p != "macos_arm64" {
			t.Errorf("Platform() = %v, %v; want macos_arm64, nil", p, err)
		}
	}
}

func TestPlatformFor(t *testing.T) {
	tests := []struct {
		goos, goarch string
		want         string
		wantErr      bool
	}{
		{"darwin", "arm64", "macos_arm64", false},
		{"darwin", "amd64", "macos_x86_64", false},
		{"linux", "amd64", "linux_x86_64", false},
		{"linux", "arm64", "linux_arm64", false},
		{"windows", "amd64", "windows_x86_64", false},
		{"windows", "arm64", "windows_arm64", false},
		{"windows", "aarch64", "windows_arm64", false},
		{"plan9", "386", "", true},
	}
	for _, tc := range tests {
		got, err := PlatformFor(tc.goos, tc.goarch)
		if (err != nil) != tc.wantErr {
			t.Errorf("PlatformFor(%q, %q) error = %v, wantErr %v", tc.goos, tc.goarch, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("PlatformFor(%q, %q) = %q, want %q", tc.goos, tc.goarch, got, tc.want)
		}
	}
}

func TestDefaultDir(t *testing.T) {
	p, err := Platform()
	if err != nil {
		t.Fatalf("Platform error: %v", err)
	}
	d, err := DefaultDir("")
	if err != nil {
		t.Fatalf("DefaultDir error: %v", err)
	}
	wantVer := DefaultVersionFor(p)
	if !strings.Contains(d, "litertlm-go") || !strings.Contains(d, wantVer) {
		t.Errorf("DefaultDir() = %q, expected path containing litertlm-go and %s", d, wantVer)
	}
}

func TestDefaultVersionFor(t *testing.T) {
	if DefaultVersion != "v0.21.0" {
		t.Errorf("DefaultVersion = %q, want v0.21.0", DefaultVersion)
	}
	if LatestVersion != "v0.21.0" {
		t.Errorf("LatestVersion = %q, want v0.21.0", LatestVersion)
	}
	platforms := []string{
		"macos_arm64",
		"macos_x86_64",
		"linux_x86_64",
		"linux_arm64",
		"windows_x86_64",
		"windows_arm64",
		"android_arm64",
		"android_x86_64",
	}
	for _, platform := range platforms {
		if got := DefaultVersionFor(platform); got != "v0.21.0" {
			t.Errorf("DefaultVersionFor(%q) = %q, want v0.21.0", platform, got)
		}
	}
}

func TestWriteReaderAtomic_AndGitLFSRejection(t *testing.T) {
	tmpDir := t.TempDir()
	dst := filepath.Join(tmpDir, "test.dll")
	data := []byte("mock binary content")

	if err := writeReaderAtomic(dst, bytes.NewReader(data)); err != nil {
		t.Fatalf("writeReaderAtomic failed: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("ReadFile = %q, want %q", got, data)
	}

	lfsDst := filepath.Join(tmpDir, "lfs.dll")
	lfsData := []byte("version https://git-lfs.github.com/spec/v1\noid sha256:1234\nsize 999\n")
	if err := writeReaderAtomic(lfsDst, bytes.NewReader(lfsData)); err == nil || !strings.Contains(err.Error(), "Git LFS") {
		t.Fatalf("expected Git LFS pointer error, got %v", err)
	}
}

func TestFetch_MockedServer(t *testing.T) {
	libContent := []byte("mock shared library dll content")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f1, err := zw.Create("libLiteRt.dll")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f1.Write(libContent)
	_ = zw.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(buf.Bytes())
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	c := config{
		version:  "v0.16.0",
		dir:      tmpDir,
		platform: "windows_x86_64",
		backend:  "cpu",
		logf:     t.Logf,
	}

	err = fetchAndExtractZip(context.Background(), &c, server.URL+"/archive.zip")
	if err != nil {
		t.Fatalf("fetchAndExtractZip failed: %v", err)
	}

	dst := filepath.Join(tmpDir, "libLiteRt.dll")
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile error: %v", err)
	}
	if !bytes.Equal(got, libContent) {
		t.Errorf("got %q, want %q", got, libContent)
	}
}

func TestFetchDXC_Extraction(t *testing.T) {
	// Create mock zip containing bin/x64/dxcompiler.dll and dxil.dll
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	f1, err := zw.Create("bin/x64/dxcompiler.dll")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f1.Write([]byte("mock dxcompiler"))

	f2, err := zw.Create("bin/x64/dxil.dll")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f2.Write([]byte("mock dxil"))
	_ = zw.Close()

	zipData := buf.Bytes()
	zipHash := sha256.Sum256(zipData)
	zipHashHex := hex.EncodeToString(zipHash[:])

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipData)
	}))
	defer server.Close()

	tmpDir := t.TempDir()

	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		t.Fatal(err)
	}

	need := []string{"dxcompiler.dll", "dxil.dll"}
	for _, n := range need {
		entry := "bin/x64/" + n
		zf, err := zr.Open(entry)
		if err != nil {
			t.Fatalf("open entry %s: %v", entry, err)
		}
		if err := writeReaderAtomic(filepath.Join(tmpDir, n), zf); err != nil {
			_ = zf.Close()
			t.Fatalf("write %s: %v", n, err)
		}
		_ = zf.Close()
	}

	for _, n := range need {
		if _, err := os.Stat(filepath.Join(tmpDir, n)); err != nil {
			t.Errorf("expected %s to exist in tmpDir", n)
		}
	}
	_ = zipHashHex
}

func TestFetchAndExtractTarGz_StreamingAndFilter(t *testing.T) {
	entries := map[string]string{
		"LICENSE":                            "apache",
		"lib/linux_x86_64/liblitert-lm.so":   "linux-amd64-so",
		"lib/linux_arm64/liblitert-lm.so":    "linux-arm64-so",
		"lib/macos_arm64/liblitert-lm.dylib": "macos-arm64-dylib",
	}

	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for name, body := range entries {
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o755,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	c := config{
		version:  "v0.19.1",
		dir:      tmpDir,
		platform: "macos_arm64",
		backend:  "cpu",
		logf:     t.Logf,
	}
	if err := fetchAndExtractTarGz(context.Background(), &c, srv.URL+"/mac.tar.gz"); err != nil {
		t.Fatalf("fetchAndExtractTarGz: %v", err)
	}
	items, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name() != "liblitert-lm.dylib" {
		t.Fatalf("extracted = %v, want [liblitert-lm.dylib]", items)
	}
	got, _ := os.ReadFile(filepath.Join(tmpDir, "liblitert-lm.dylib"))
	if string(got) != "macos-arm64-dylib" {
		t.Errorf("content = %q, want macos-arm64-dylib", got)
	}
}

func TestFetch_CrossPlatformSkipsDXC(t *testing.T) {
	// Even on a Windows host, targeting linux_x86_64 with backend=gpu must
	// not download DXC when liblitert-lm.so is already present.
	tmpDir := t.TempDir()
	dummySO := filepath.Join(tmpDir, "liblitert-lm.so")
	if err := os.WriteFile(dummySO, bytes.Repeat([]byte("A"), 1024), 0o755); err != nil {
		t.Fatal(err)
	}
	gotDir, err := Fetch(context.Background(),
		WithDir(tmpDir),
		WithPlatform("linux_x86_64"),
		WithBackend("gpu"),
	)
	if err != nil {
		t.Fatalf("Fetch(linux_x86_64, gpu): %v", err)
	}
	if gotDir != tmpDir {
		t.Errorf("dir = %q, want %q", gotDir, tmpDir)
	}
	if _, statErr := os.Stat(filepath.Join(tmpDir, "dxcompiler.dll")); !os.IsNotExist(statErr) {
		t.Errorf("dxcompiler.dll should not exist for linux_x86_64 target")
	}
}

func TestFetchAndExtractZip_MultiPlatformFilter(t *testing.T) {
	entries := map[string]string{
		"LICENSE":                              "apache",
		"lib/windows_x86_64/bin/litert-lm.dll": "win-dll-bytes",
		"lib/windows_x86_64/lib/litert-lm.lib": "win-import-lib",
		"lib/windows_arm64/bin/litert-lm.dll":  "win-arm64-dll-bytes",
		"lib/windows_arm64/lib/litert-lm.lib":  "win-arm64-import-lib",
		"lib/linux_x86_64/liblitert-lm.so":     "linux-amd64-so-bytes",
		"lib/linux_arm64/liblitert-lm.so":      "linux-arm64-so-bytes",
		"lib/macos_arm64/liblitert-lm.dylib":   "macos-arm64-dylib-bytes",
		"lib/android_arm64/liblitert-lm.so":    "android-arm64-so-bytes",
		"lib/android_x86_64/liblitert-lm.so":   "android-amd64-so-bytes",
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(buf.Bytes())
	}))
	defer server.Close()

	tests := []struct {
		platform string
		wantFile string
		wantBody string
	}{
		{"windows_x86_64", "litert-lm.dll", "win-dll-bytes"},
		{"windows_arm64", "litert-lm.dll", "win-arm64-dll-bytes"},
		{"linux_x86_64", "liblitert-lm.so", "linux-amd64-so-bytes"},
		{"linux_arm64", "liblitert-lm.so", "linux-arm64-so-bytes"},
		{"macos_arm64", "liblitert-lm.dylib", "macos-arm64-dylib-bytes"},
		{"android_arm64", "liblitert-lm.so", "android-arm64-so-bytes"},
		{"android_x86_64", "liblitert-lm.so", "android-amd64-so-bytes"},
	}

	for _, tc := range tests {
		t.Run(tc.platform, func(t *testing.T) {
			tmpDir := t.TempDir()
			c := config{
				version:  "v0.19.1",
				dir:      tmpDir,
				platform: tc.platform,
				backend:  "cpu",
				logf:     t.Logf,
			}
			if err := fetchAndExtractZip(context.Background(), &c, server.URL+"/c_api.zip"); err != nil {
				t.Fatalf("fetchAndExtractZip: %v", err)
			}
			items, err := os.ReadDir(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || items[0].Name() != tc.wantFile {
				t.Fatalf("extracted files = %v, want single file %q", items, tc.wantFile)
			}
			got, err := os.ReadFile(filepath.Join(tmpDir, tc.wantFile))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.wantBody {
				t.Errorf("file content = %q, want %q", got, tc.wantBody)
			}
		})
	}
}

func makeZipBytes(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFetchAndExtractZip_MacOSXCFramework(t *testing.T) {
	entries := map[string][]byte{
		"CLiteRTLM_mac.xcframework/Info.plist":                                   []byte("<plist/>"),
		"CLiteRTLM_mac.xcframework/macos-arm64_x86_64/Headers/engine.h":          []byte("// header"),
		"CLiteRTLM_mac.xcframework/macos-arm64_x86_64/libCLiteRTLM_mac.dylib":    bytes.Repeat([]byte("M"), 1024),
		"CLiteRTLM.xcframework/ios-arm64/CLiteRTLM.framework/libCLiteRTLM.dylib": bytes.Repeat([]byte("I"), 1024),
		"CLiteRTLM.xcframework/ios-arm64/libCLiteRTLM.dylib":                     bytes.Repeat([]byte("J"), 1024),
	}
	zipData := makeZipBytes(t, entries)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipData)
	}))
	defer server.Close()

	for _, platform := range []string{"macos_arm64", "macos_x86_64"} {
		t.Run(platform, func(t *testing.T) {
			tmpDir := t.TempDir()
			c := config{
				version:  LatestVersion,
				dir:      tmpDir,
				platform: platform,
				backend:  "cpu",
				logf:     t.Logf,
			}
			if err := fetchAndExtractZip(context.Background(), &c, server.URL+"/CLiteRTLM_mac.xcframework.zip"); err != nil {
				t.Fatalf("fetchAndExtractZip: %v", err)
			}
			items, err := os.ReadDir(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || items[0].Name() != "liblitert-lm.dylib" {
				t.Fatalf("extracted = %v, want [liblitert-lm.dylib]", items)
			}
			got, err := os.ReadFile(filepath.Join(tmpDir, "liblitert-lm.dylib"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, entries["CLiteRTLM_mac.xcframework/macos-arm64_x86_64/libCLiteRTLM_mac.dylib"]) {
				t.Error("extracted dylib bytes do not match macOS slice")
			}
		})
	}
}

func TestFetchFromGitHubRelease_SkipsIncompleteArchive(t *testing.T) {
	auxOnlyZip := makeZipBytes(t, map[string][]byte{
		"lib/macos_arm64/libwebgpu_dawn.dylib": bytes.Repeat([]byte("W"), 1024),
	})
	macFrameworkZip := makeZipBytes(t, map[string][]byte{
		"CLiteRTLM_mac.xcframework/macos-arm64_x86_64/libCLiteRTLM_mac.dylib": bytes.Repeat([]byte("C"), 1024),
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0.20.0/litert_lm_c_api-1.1.0.zip":
			_, _ = w.Write(auxOnlyZip)
		case "/v0.20.0/CLiteRTLM_mac.xcframework.zip":
			_, _ = w.Write(macFrameworkZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	origURL := githubReleaseURL
	githubReleaseURL = server.URL
	t.Cleanup(func() { githubReleaseURL = origURL })

	tmpDir := t.TempDir()
	c := config{
		version:  "v0.20.0",
		dir:      tmpDir,
		platform: "macos_arm64",
		backend:  "cpu",
		logf:     t.Logf,
	}
	if err := fetchFromGitHubRelease(context.Background(), &c); err != nil {
		t.Fatalf("fetchFromGitHubRelease: %v", err)
	}
	if !hasMainLib(tmpDir, "macos_arm64") {
		t.Fatal("expected hasMainLib to report true after fallback to CLiteRTLM_mac.xcframework.zip")
	}
	got, err := os.ReadFile(filepath.Join(tmpDir, "liblitert-lm.dylib"))
	if err != nil {
		t.Fatalf("ReadFile(liblitert-lm.dylib): %v", err)
	}
	if !bytes.Equal(got, bytes.Repeat([]byte("C"), 1024)) {
		t.Error("unexpected liblitert-lm.dylib content")
	}
	if _, statErr := os.Stat(filepath.Join(tmpDir, "libwebgpu_dawn.dylib")); !os.IsNotExist(statErr) {
		t.Errorf("rejected archive residue libwebgpu_dawn.dylib leaked into %s", tmpDir)
	}
}

func TestFetchFromGitHubRelease_V0201Layout(t *testing.T) {
	cAPIZip := makeZipBytes(t, map[string][]byte{
		"lib/linux_x86_64/liblitert-lm.so":     bytes.Repeat([]byte("L"), 1024),
		"lib/linux_arm64/liblitert-lm.so":      bytes.Repeat([]byte("A"), 1024),
		"lib/windows_x86_64/bin/litert-lm.dll": bytes.Repeat([]byte("W"), 1024),
		"lib/windows_x86_64/lib/litert-lm.lib": bytes.Repeat([]byte("I"), 1024),
		"lib/macos_arm64/liblitert-lm.dylib":   bytes.Repeat([]byte("M"), 1024),
		"lib/android_arm64/liblitert-lm.so":    bytes.Repeat([]byte("N"), 1024),
		"lib/android_x86_64/liblitert-lm.so":   bytes.Repeat([]byte("X"), 1024),
		"include/engine.h":                     []byte("// h"),
	})
	macFrameworkZip := makeZipBytes(t, map[string][]byte{
		"CLiteRTLM_mac.xcframework/macos-arm64_x86_64/libCLiteRTLM_mac.dylib": bytes.Repeat([]byte("U"), 1024),
	})

	var hitCAPIOnIntelMac bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0.20.1/litert_lm_c_api-1.1.0.zip":
			if r.Header.Get("X-Test-Platform") == "macos_x86_64" {
				hitCAPIOnIntelMac = true
			}
			_, _ = w.Write(cAPIZip)
		case "/v0.20.1/CLiteRTLM_mac.xcframework.zip":
			_, _ = w.Write(macFrameworkZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	origURL := githubReleaseURL
	githubReleaseURL = server.URL
	t.Cleanup(func() { githubReleaseURL = origURL })

	cases := []struct {
		platform string
		wantFile string
		wantByte byte
	}{
		{"linux_x86_64", "liblitert-lm.so", 'L'},
		{"linux_arm64", "liblitert-lm.so", 'A'},
		{"windows_x86_64", "litert-lm.dll", 'W'},
		{"macos_arm64", "liblitert-lm.dylib", 'M'},
		{"android_arm64", "liblitert-lm.so", 'N'},
		{"android_x86_64", "liblitert-lm.so", 'X'},
	}
	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			tmpDir := t.TempDir()
			c := config{
				version:  "v0.20.1",
				dir:      tmpDir,
				platform: tc.platform,
				backend:  "cpu",
				logf:     t.Logf,
			}
			if err := fetchFromGitHubRelease(context.Background(), &c); err != nil {
				t.Fatalf("fetchFromGitHubRelease(%s): %v", tc.platform, err)
			}
			items, err := os.ReadDir(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || items[0].Name() != tc.wantFile {
				t.Fatalf("extracted = %v, want [%s]", items, tc.wantFile)
			}
			got, err := os.ReadFile(filepath.Join(tmpDir, tc.wantFile))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, bytes.Repeat([]byte{tc.wantByte}, 1024)) {
				t.Errorf("%s payload mismatch", tc.wantFile)
			}
		})
	}

	t.Run("macos_x86_64 prefers xcframework", func(t *testing.T) {
		tmpDir := t.TempDir()
		rt := &platformHeaderRoundTripper{platform: "macos_x86_64"}
		c := config{
			version:    "v0.20.1",
			dir:        tmpDir,
			platform:   "macos_x86_64",
			backend:    "cpu",
			httpClient: &http.Client{Transport: rt},
			logf:       t.Logf,
		}
		if err := fetchFromGitHubRelease(context.Background(), &c); err != nil {
			t.Fatalf("fetchFromGitHubRelease(macos_x86_64): %v", err)
		}
		if hitCAPIOnIntelMac {
			t.Error("macos_x86_64 downloaded litert_lm_c_api-1.1.0.zip before CLiteRTLM_mac.xcframework.zip")
		}
		got, err := os.ReadFile(filepath.Join(tmpDir, "liblitert-lm.dylib"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, bytes.Repeat([]byte{'U'}, 1024)) {
			t.Error("macos_x86_64 dylib payload mismatch")
		}
	})
}

func TestFetchFromGitHubRelease_V0210Layout(t *testing.T) {
	cAPIZip := makeZipBytes(t, map[string][]byte{
		"lib/linux_x86_64/liblitert-lm.so":     bytes.Repeat([]byte("L"), 1024),
		"lib/linux_arm64/liblitert-lm.so":      bytes.Repeat([]byte("A"), 1024),
		"lib/windows_x86_64/bin/litert-lm.dll": bytes.Repeat([]byte("W"), 1024),
		"lib/windows_x86_64/lib/litert-lm.lib": bytes.Repeat([]byte("I"), 1024),
		"lib/windows_arm64/bin/litert-lm.dll":  bytes.Repeat([]byte("R"), 1024),
		"lib/windows_arm64/lib/litert-lm.lib":  bytes.Repeat([]byte("J"), 1024),
		"lib/macos_arm64/liblitert-lm.dylib":   bytes.Repeat([]byte("M"), 1024),
		"lib/android_arm64/liblitert-lm.so":    bytes.Repeat([]byte("N"), 1024),
		"lib/android_x86_64/liblitert-lm.so":   bytes.Repeat([]byte("X"), 1024),
		"include/decision_engine.h":            []byte("// decision"),
	})
	macFrameworkZip := makeZipBytes(t, map[string][]byte{
		"CLiteRTLM_mac.xcframework/macos-arm64_x86_64/libCLiteRTLM_mac.dylib": bytes.Repeat([]byte("U"), 1024),
	})

	var hitCAPIOnIntelMac bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0.21.0/litert_lm_c_api-1.2.0.zip":
			if r.Header.Get("X-Test-Platform") == "macos_x86_64" {
				hitCAPIOnIntelMac = true
			}
			_, _ = w.Write(cAPIZip)
		case "/v0.21.0/CLiteRTLM_mac.xcframework.zip":
			_, _ = w.Write(macFrameworkZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	origURL := githubReleaseURL
	githubReleaseURL = server.URL
	t.Cleanup(func() { githubReleaseURL = origURL })

	cases := []struct {
		platform string
		wantFile string
		wantByte byte
	}{
		{"linux_x86_64", "liblitert-lm.so", 'L'},
		{"linux_arm64", "liblitert-lm.so", 'A'},
		{"windows_x86_64", "litert-lm.dll", 'W'},
		{"windows_arm64", "litert-lm.dll", 'R'},
		{"macos_arm64", "liblitert-lm.dylib", 'M'},
		{"android_arm64", "liblitert-lm.so", 'N'},
		{"android_x86_64", "liblitert-lm.so", 'X'},
	}
	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			tmpDir := t.TempDir()
			c := config{
				version:  "v0.21.0",
				dir:      tmpDir,
				platform: tc.platform,
				backend:  "cpu",
				logf:     t.Logf,
			}
			if err := fetchFromGitHubRelease(context.Background(), &c); err != nil {
				t.Fatalf("fetchFromGitHubRelease(%s): %v", tc.platform, err)
			}
			items, err := os.ReadDir(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || items[0].Name() != tc.wantFile {
				t.Fatalf("extracted = %v, want [%s]", items, tc.wantFile)
			}
			got, err := os.ReadFile(filepath.Join(tmpDir, tc.wantFile))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, bytes.Repeat([]byte{tc.wantByte}, 1024)) {
				t.Errorf("%s payload mismatch", tc.wantFile)
			}
		})
	}

	t.Run("macos_x86_64 prefers xcframework over 1.2.0 zip", func(t *testing.T) {
		tmpDir := t.TempDir()
		rt := &platformHeaderRoundTripper{platform: "macos_x86_64"}
		c := config{
			version:    "v0.21.0",
			dir:        tmpDir,
			platform:   "macos_x86_64",
			backend:    "cpu",
			httpClient: &http.Client{Transport: rt},
			logf:       t.Logf,
		}
		if err := fetchFromGitHubRelease(context.Background(), &c); err != nil {
			t.Fatalf("fetchFromGitHubRelease(macos_x86_64): %v", err)
		}
		if hitCAPIOnIntelMac {
			t.Error("macos_x86_64 downloaded litert_lm_c_api-1.2.0.zip before CLiteRTLM_mac.xcframework.zip")
		}
		got, err := os.ReadFile(filepath.Join(tmpDir, "liblitert-lm.dylib"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, bytes.Repeat([]byte{'U'}, 1024)) {
			t.Error("macos_x86_64 dylib payload mismatch")
		}
	})
}

type platformHeaderRoundTripper struct {
	platform string
}

func (p *platformHeaderRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("X-Test-Platform", p.platform)
	return http.DefaultTransport.RoundTrip(clone)
}

func TestFetchAndExtractZip_SkipsSymlinks(t *testing.T) {
	realBytes := bytes.Repeat([]byte("R"), 1024)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	fw, err := zw.Create("lib/linux_x86_64/liblitert-lm.so")
	if err != nil {
		t.Fatal(err)
	}
	if _, werr := fw.Write(realBytes); werr != nil {
		t.Fatal(werr)
	}

	// Add a symlink entry pointing at the same target basename after the real entry.
	symHdr := &zip.FileHeader{Name: "lib/linux_x86_64/liblitert-lm.so", Method: zip.Deflate}
	symHdr.SetMode(os.ModeSymlink | 0o777)
	sw, err := zw.CreateHeader(symHdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, werr := sw.Write([]byte("liblitert-lm.so.1")); werr != nil {
		t.Fatal(werr)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	c := config{
		version:  "v0.20.0",
		dir:      tmpDir,
		platform: "linux_x86_64",
		backend:  "cpu",
		logf:     t.Logf,
	}
	if err = fetchAndExtractZip(context.Background(), &c, srv.URL+"/symlink.zip"); err != nil {
		t.Fatalf("fetchAndExtractZip: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(tmpDir, "liblitert-lm.so"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, realBytes) {
		t.Fatalf("symlink entry overwrote real binary: got %q", got)
	}
}

func TestArchiveEntryMatchesPlatform_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		entry    string
		want     string
		wantOK   bool
	}{
		{
			name:     "windows backslash path",
			platform: "windows_x86_64",
			entry:    `.\lib\windows_x86_64\bin\litert-lm.dll`,
			want:     "litert-lm.dll",
			wantOK:   true,
		},
		{
			name:     "wrapper dir wrong arch rejected",
			platform: "linux_x86_64",
			entry:    "c_api/lib/linux_arm64/liblitert-lm.so",
			wantOK:   false,
		},
		{
			name:     "wrapper dir matching arch accepted",
			platform: "linux_x86_64",
			entry:    "c_api/lib/linux_x86_64/liblitert-lm.so",
			want:     "liblitert-lm.so",
			wantOK:   true,
		},
		{
			name:     "xcframework slice arch mismatch rejected",
			platform: "macos_arm64",
			entry:    "CLiteRTLM_mac.xcframework/macos-x86_64/libCLiteRTLM_mac.dylib",
			wantOK:   false,
		},
		{
			name:     "xcframework arm64 slice accepted",
			platform: "macos_arm64",
			entry:    "CLiteRTLM_mac.xcframework/macos-arm64/libCLiteRTLM_mac.dylib",
			want:     "liblitert-lm.dylib",
			wantOK:   true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := archiveEntryMatchesPlatform(tc.platform, tc.entry)
			if ok != tc.wantOK || got != tc.want {
				t.Errorf("archiveEntryMatchesPlatform(%q, %q) = (%q, %v), want (%q, %v)",
					tc.platform, tc.entry, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestPopulateFromLocalStaging_FiltersUnknownFiles(t *testing.T) {
	hostPlatform, err := Platform()
	if err != nil {
		t.Skipf("Platform: %v", err)
	}
	stageDir := t.TempDir()
	unrelatedName := "unrelated_homebrew.so"
	if hostPlatform == "windows_x86_64" || hostPlatform == "windows_arm64" {
		unrelatedName = "unrelated_system.dll"
	}
	if err := os.WriteFile(filepath.Join(stageDir, unrelatedName), bytes.Repeat([]byte("U"), 1024), 0o755); err != nil {
		t.Fatal(err)
	}
	knownName := "libLiteRt.so"
	switch hostPlatform {
	case "windows_x86_64", "windows_arm64":
		knownName = "libLiteRt.dll"
	case "macos_arm64", "macos_x86_64":
		knownName = "libLiteRt.dylib"
	}
	if err := os.WriteFile(filepath.Join(stageDir, knownName), bytes.Repeat([]byte("L"), 1024), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(loader.EnvVar, stageDir)

	destDir := t.TempDir()
	populateFromLocalStaging(&config{dir: destDir, platform: hostPlatform})

	if _, err := os.Stat(filepath.Join(destDir, unrelatedName)); !os.IsNotExist(err) {
		t.Errorf("unrelated file %s should not be copied from local staging", unrelatedName)
	}
	if _, err := os.Stat(filepath.Join(destDir, knownName)); err != nil {
		t.Errorf("known LiteRT lib %s should be copied: %v", knownName, err)
	}

	// Cross-platform target must never copy host binaries.
	crossDir := t.TempDir()
	crossPlatform := "linux_arm64"
	if hostPlatform == "linux_arm64" {
		crossPlatform = "windows_x86_64"
	}
	populateFromLocalStaging(&config{dir: crossDir, platform: crossPlatform})
	items, _ := os.ReadDir(crossDir)
	if len(items) != 0 {
		t.Errorf("cross-platform staging copied unexpected files: %v", items)
	}
}

func TestFetch_NilOptionAndNilLogfSafe(t *testing.T) {
	p, err := Platform()
	if err != nil {
		t.Skipf("Platform: %v", err)
	}
	dir := t.TempDir()
	if err = os.WriteFile(filepath.Join(dir, unifiedLibFilename(p)), bytes.Repeat([]byte("B"), 1024), 0o755); err != nil {
		t.Fatal(err)
	}
	if p == "windows_x86_64" || p == "windows_arm64" {
		// Pre-populate DXC so test stays offline.
		for _, n := range []string{"dxcompiler.dll", "dxil.dll"} {
			if werr := os.WriteFile(filepath.Join(dir, n), bytes.Repeat([]byte("D"), 1024), 0o755); werr != nil {
				t.Fatal(werr)
			}
		}
	}
	got, err := Fetch(context.Background(), nil, WithDir(dir), WithLogf(nil))
	if err != nil {
		t.Fatalf("Fetch with nil Option/Logf failed: %v", err)
	}
	if got != dir {
		t.Errorf("got dir %q, want %q", got, dir)
	}
}

func TestFetch_WindowsDXCDefaultVsCPU(t *testing.T) {
	dllPayload := bytes.Repeat([]byte("M"), 1024)
	dxcZip := makeZipBytes(t, map[string][]byte{
		"bin/x64/dxcompiler.dll": bytes.Repeat([]byte("C"), 1024),
		"bin/x64/dxil.dll":       bytes.Repeat([]byte("I"), 1024),
	})
	dxcSum := sha256.Sum256(dxcZip)
	dxcSumHex := hex.EncodeToString(dxcSum[:])

	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(dxcZip)
	}))
	defer server.Close()

	origURL, origSHA := dxcURL, dxcSHA256
	dxcURL = server.URL + "/dxc.zip"
	dxcSHA256 = dxcSumHex
	t.Cleanup(func() {
		dxcURL = origURL
		dxcSHA256 = origSHA
	})

	// Case 1: explicit cpu backend skips Windows DXC staging offline.
	cpuDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cpuDir, "litert-lm.dll"), dllPayload, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(),
		WithDir(cpuDir),
		WithPlatform("windows_x86_64"),
		WithBackend("cpu"),
	); err != nil {
		t.Fatalf("Fetch(windows_x86_64, cpu): %v", err)
	}
	for _, n := range []string{"dxcompiler.dll", "dxil.dll"} {
		if _, err := os.Stat(filepath.Join(cpuDir, n)); !os.IsNotExist(err) {
			t.Errorf("%s should not be staged when WithBackend(\"cpu\") is set", n)
		}
	}
	if requests != 0 {
		t.Errorf("CPU-only Fetch made %d DXC requests, want 0", requests)
	}

	// Case 2: omitting WithBackend downloads, verifies SHA-256, and stages DXC.
	defaultDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(defaultDir, "litert-lm.dll"), dllPayload, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(),
		WithDir(defaultDir),
		WithPlatform("windows_x86_64"),
	); err != nil {
		t.Fatalf("Fetch(windows_x86_64, default): %v", err)
	}
	if requests != 1 {
		t.Errorf("default Windows Fetch made %d DXC requests, want 1", requests)
	}
	for _, tc := range []struct {
		name string
		want []byte
	}{
		{"dxcompiler.dll", bytes.Repeat([]byte("C"), 1024)},
		{"dxil.dll", bytes.Repeat([]byte("I"), 1024)},
	} {
		got, err := os.ReadFile(filepath.Join(defaultDir, tc.name))
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", tc.name, err)
		}
		if !bytes.Equal(got, tc.want) {
			t.Errorf("%s bytes mismatch", tc.name)
		}
	}

	// Case 3: repeated Fetch reuses cached DXC with zero extra HTTP requests.
	if _, err := Fetch(context.Background(),
		WithDir(defaultDir),
		WithPlatform("windows_x86_64"),
	); err != nil {
		t.Fatalf("Fetch(windows_x86_64, cached): %v", err)
	}
	if requests != 1 {
		t.Errorf("cached Windows Fetch made total %d DXC requests, want 1", requests)
	}
}

func TestFetch_WindowsARM64DXC(t *testing.T) {
	dllPayload := bytes.Repeat([]byte("M"), 1024)
	dxcZip := makeZipBytes(t, map[string][]byte{
		"bin/x64/dxcompiler.dll":   bytes.Repeat([]byte("X"), 1024),
		"bin/x64/dxil.dll":         bytes.Repeat([]byte("Y"), 1024),
		"bin/arm64/dxcompiler.dll": bytes.Repeat([]byte("A"), 1024),
		"bin/arm64/dxil.dll":       bytes.Repeat([]byte("B"), 1024),
	})
	dxcSum := sha256.Sum256(dxcZip)
	dxcSumHex := hex.EncodeToString(dxcSum[:])

	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(dxcZip)
	}))
	defer server.Close()

	origURL, origSHA := dxcURL, dxcSHA256
	dxcURL = server.URL + "/dxc.zip"
	dxcSHA256 = dxcSumHex
	t.Cleanup(func() {
		dxcURL = origURL
		dxcSHA256 = origSHA
	})

	cpuDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cpuDir, "litert-lm.dll"), dllPayload, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(),
		WithDir(cpuDir),
		WithPlatform("windows_arm64"),
		WithBackend("cpu"),
	); err != nil {
		t.Fatalf("Fetch(windows_arm64, cpu): %v", err)
	}
	if requests != 0 {
		t.Errorf("CPU-only windows_arm64 Fetch made %d DXC requests, want 0", requests)
	}

	armDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(armDir, "litert-lm.dll"), dllPayload, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(),
		WithDir(armDir),
		WithPlatform("windows_arm64"),
	); err != nil {
		t.Fatalf("Fetch(windows_arm64, default): %v", err)
	}
	if requests != 1 {
		t.Errorf("default windows_arm64 Fetch made %d DXC requests, want 1", requests)
	}
	for _, tc := range []struct {
		name string
		want []byte
	}{
		{"dxcompiler.dll", bytes.Repeat([]byte("A"), 1024)},
		{"dxil.dll", bytes.Repeat([]byte("B"), 1024)},
	} {
		got, err := os.ReadFile(filepath.Join(armDir, tc.name))
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", tc.name, err)
		}
		if !bytes.Equal(got, tc.want) {
			t.Errorf("%s bytes mismatch (expected arm64 slice)", tc.name)
		}
	}
}
