// Command cifetch stages the LiteRT-LM shared library and public micro-models
// for automated E2E integration tests using libfetch and litertlm.FetchModel.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/vladimirvivien/litertlm-go/pkg/libfetch"
	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

const (
	defaultLibVersion = "v0.21.0"
	defaultLLMModel   = "litert-community/MNN-Pocket-0.3B:MNN-Pocket-0.3B_int8_ekv2048.litertlm"
	defaultEmbedModel = "litert-community/embeddinggemma-2-text-270m-litert-lm"
	maxAttempts       = 3
	retryDelay        = 2 * time.Second
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fatalf("resolve user home dir: %v", err)
	}

	libVersion := flag.String("lib-version", defaultLibVersion, "LiteRT-LM release version to fetch")
	libCache := flag.String("lib-cache", filepath.Join(home, "litertlm-ci-cache", "lib"), "directory to cache the staged shared library")
	modelCache := flag.String("model-cache", filepath.Join(home, "litertlm-ci-cache", "models"), "directory to cache downloaded .litertlm models")
	llmModel := flag.String("llm-model", defaultLLMModel, "public LLM model identifier to fetch")
	embedModel := flag.String("embed-model", defaultEmbedModel, "public embedding model identifier to fetch")
	githubEnv := flag.String("github-env", os.Getenv("GITHUB_ENV"), "optional GitHub Actions GITHUB_ENV file to append test env vars")
	flag.Parse()

	ctx := context.Background()
	platform, err := libfetch.PlatformFor(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		fatalf("resolve platform: %v", err)
	}

	libDir, err := retry(ctx, "fetch library", func() (string, error) {
		return libfetch.Fetch(ctx,
			libfetch.WithPlatform(platform),
			libfetch.WithVersion(*libVersion),
			libfetch.WithDir(*libCache),
			libfetch.WithLogf(func(format string, args ...any) {
				fmt.Printf("[libfetch] "+format+"\n", args...)
			}),
		)
	})
	if err != nil {
		fatalf("fetch library %s (%s): %v", *libVersion, platform, err)
	}
	if err = ensureDirNonEmpty(libDir); err != nil {
		fatalf("verify library dir %s: %v", libDir, err)
	}

	llmPath, err := retry(ctx, "fetch LLM model", func() (string, error) {
		return litertlm.FetchModel(ctx, *llmModel, litertlm.WithModelDir(*modelCache))
	})
	if err != nil {
		fatalf("fetch LLM model %s: %v", *llmModel, err)
	}
	llmSize, err := ensureFileNonEmpty(llmPath)
	if err != nil {
		fatalf("verify LLM model %s: %v", llmPath, err)
	}

	embedPath, err := retry(ctx, "fetch embedding model", func() (string, error) {
		return litertlm.FetchModel(ctx, *embedModel, litertlm.WithModelDir(*modelCache))
	})
	if err != nil {
		fatalf("fetch embedding model %s: %v", *embedModel, err)
	}
	embedSize, err := ensureFileNonEmpty(embedPath)
	if err != nil {
		fatalf("verify embedding model %s: %v", embedPath, err)
	}

	fmt.Printf("LITERTLM_TEST_LIB=%s\n", libDir)
	fmt.Printf("LITERTLM_TEST_MODEL=%s (%d bytes)\n", llmPath, llmSize)
	fmt.Printf("LITERTLM_TEST_EMBED_MODEL=%s (%d bytes)\n", embedPath, embedSize)

	if *githubEnv != "" {
		if err = appendGitHubEnv(*githubEnv, libDir, llmPath, embedPath); err != nil {
			fatalf("append GITHUB_ENV %s: %v", *githubEnv, err)
		}
	}
}

func retry(ctx context.Context, label string, fn func() (string, error)) (string, error) {
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		val, err := fn()
		if err == nil {
			return val, nil
		}
		lastErr = err
		if attempt == maxAttempts {
			break
		}
		fmt.Fprintf(os.Stderr, "%s attempt %d/%d failed: %v; retrying in %s\n", label, attempt, maxAttempts, err, retryDelay)
		select {
		case <-time.After(retryDelay):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "", lastErr
}

func ensureDirNonEmpty(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		fi, statErr := e.Info()
		if statErr == nil && fi.Size() > 0 {
			return nil
		}
	}
	return fmt.Errorf("directory contains no non-empty files")
}

func ensureFileNonEmpty(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		return 0, fmt.Errorf("expected file, got directory")
	}
	if info.Size() <= 0 {
		return 0, fmt.Errorf("file is empty")
	}
	return info.Size(), nil
}

func appendGitHubEnv(envPath, libDir, llmPath, embedPath string) error {
	f, err := os.OpenFile(envPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	content := fmt.Sprintf("LITERTLM_TEST_LIB=%s\nLITERTLM_TEST_MODEL=%s\nLITERTLM_TEST_EMBED_MODEL=%s\n",
		libDir, llmPath, embedPath)
	if _, err = f.WriteString(content); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "cifetch: "+format+"\n", args...)
	os.Exit(1)
}
