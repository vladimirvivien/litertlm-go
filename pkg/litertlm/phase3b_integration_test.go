package litertlm_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
	"github.com/vladimirvivien/litertlm-go/pkg/modelfetch"
)

func TestLive_Phase3b_ExperimentalAndVersionGates(t *testing.T) {
	libDir, modelPath := requireTestModel(t)
	ctx := context.Background()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)

	client, err := litertlm.New(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(modelPath),
		litertlm.WithBackend("cpu"),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = client.Close() }()

	if err = client.SetMetalResidency(true); err != nil {
		t.Fatalf("SetMetalResidency(true): %v", err)
	}
	if err = client.SetMetalResidency(false); err != nil {
		t.Fatalf("SetMetalResidency(false): %v", err)
	}

	chat, err := client.NewChat(ctx)
	if err != nil {
		t.Fatalf("NewChat: %v", err)
	}
	defer func() { _ = chat.Close() }()

	sess, err := client.Engine().NewSession(0)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Delete()

	_, minorVer, _, verErr := litertlm.APIVersion()
	if verErr != nil {
		t.Fatalf("APIVersion: %v", verErr)
	}
	if minorVer < 1 {
		assertCUnimplemented := func(op string, callErr error) {
			t.Helper()
			if !errors.Is(callErr, litertlm.ErrUnimplemented) {
				t.Errorf("%s err = %v, want ErrUnimplemented on C API 1.0.x", op, callErr)
			}
			if _, ok := errors.AsType[*litertlm.CError](callErr); !ok {
				t.Errorf("%s err type = %T, want *CError", op, callErr)
			}
		}

		_, chatDirErr := chat.DebugCaptureDir()
		assertCUnimplemented("Chat.DebugCaptureDir", chatDirErr)

		_, sessDirErr := sess.DebugCaptureDir()
		assertCUnimplemented("Session.DebugCaptureDir", sessDirErr)

		assertCUnimplemented("SetEnableDebugger", client.Settings().SetEnableDebugger(true))

		dummyFetcher := litertlm.RangeFetcherFunc(func(context.Context, uint64, uint64, io.Writer) error { return nil })
		_, planErr := litertlm.PlanModelSync(ctx, modelPath, dummyFetcher)
		assertCUnimplemented("PlanModelSync", planErr)

		syncErr := litertlm.SyncModel(ctx, modelPath, modelPath+".tmp", dummyFetcher)
		assertCUnimplemented("SyncModel", syncErr)

		_, cacheErr := litertlm.SyncModelCache(ctx, t.TempDir(), "test-model", dummyFetcher)
		assertCUnimplemented("SyncModelCache", cacheErr)
		return
	}

	chatDir, err := chat.DebugCaptureDir()
	if err != nil {
		t.Fatalf("Chat.DebugCaptureDir: %v", err)
	}
	if chatDir != "" {
		t.Errorf("expected empty Chat.DebugCaptureDir when debugger disabled, got %q", chatDir)
	}

	sessDir, err := sess.DebugCaptureDir()
	if err != nil {
		t.Fatalf("Session.DebugCaptureDir: %v", err)
	}
	if sessDir != "" {
		t.Errorf("expected empty Session.DebugCaptureDir when debugger disabled, got %q", sessDir)
	}

	// C API 1.1.0+ live verification: debugger captures and differential ModelSync.
	dbgCache := t.TempDir()
	dbgClient, err := litertlm.New(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(modelPath),
		litertlm.WithBackend("cpu"),
		litertlm.WithCacheDir(dbgCache),
		litertlm.WithDebuggerEnabled(true),
	)
	if err != nil {
		t.Fatalf("New with debugger enabled: %v", err)
	}
	defer func() { _ = dbgClient.Close() }()

	dbgChat, err := dbgClient.NewChat(ctx)
	if err != nil {
		t.Fatalf("NewChat with debugger: %v", err)
	}
	defer func() { _ = dbgChat.Close() }()

	if _, sendErr := dbgChat.Send(ctx, "Hi.", litertlm.WithMaxOutputTokens(4)); sendErr != nil {
		t.Fatalf("dbgChat.Send: %v", sendErr)
	}
	capDir, err := dbgChat.DebugCaptureDir()
	if err != nil {
		t.Fatalf("dbgChat.DebugCaptureDir: %v", err)
	}
	if capDir == "" {
		t.Error("expected non-empty DebugCaptureDir when WithDebuggerEnabled(true)")
	} else if _, statErr := os.Stat(filepath.Join(dbgCache, capDir)); statErr != nil {
		t.Errorf("expected debug capture directory on disk (%s): %v", filepath.Join(dbgCache, capDir), statErr)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, openErr := os.Open(modelPath)
		if openErr != nil {
			http.Error(w, openErr.Error(), http.StatusInternalServerError)
			return
		}
		defer func() { _ = f.Close() }()
		info, statErr := f.Stat()
		if statErr != nil {
			http.Error(w, statErr.Error(), http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, filepath.Base(modelPath), info.ModTime(), f)
	}))
	defer srv.Close()

	fetcher := modelfetch.NewHTTPRangeFetcher(srv.Client(), srv.URL+"/model.litertlm")
	plan, err := litertlm.PlanModelSync(ctx, modelPath, fetcher, litertlm.WithModelSyncLib(libDir))
	if err != nil {
		t.Fatalf("PlanModelSync: %v", err)
	}
	if plan.TotalRemoteSize == 0 || strings.TrimSpace(plan.Summary) == "" {
		t.Fatalf("PlanModelSync = %+v, want TotalRemoteSize>0 and non-empty Summary", plan)
	}
	if strings.Contains(plan.Summary, "Local: (none)") {
		t.Logf("model %s has unhashed container sections; skipping UpToDate=true assertion", filepath.Base(modelPath))
		if plan.BytesToDownload != plan.TotalRemoteSize {
			t.Errorf("PlanModelSync unhashed BytesToDownload = %d, want %d", plan.BytesToDownload, plan.TotalRemoteSize)
		}
	} else if !plan.UpToDate || plan.BytesToDownload != 0 {
		t.Errorf("PlanModelSync = %+v, want UpToDate=true, BytesToDownload=0", plan)
	}

	syncCache := t.TempDir()
	cachedPath, err := litertlm.SyncModelCache(ctx, syncCache, "ci-sync-model", fetcher,
		litertlm.WithModelSyncLib(libDir),
	)
	if err != nil {
		t.Fatalf("SyncModelCache: %v", err)
	}
	if _, statErr := os.Stat(cachedPath); statErr != nil {
		t.Fatalf("SyncModelCache output missing (%s): %v", cachedPath, statErr)
	}

	timeoutFetcher := litertlm.RangeFetcherFunc(func(context.Context, uint64, uint64, io.Writer) error {
		return context.DeadlineExceeded
	})
	offlinePath, err := litertlm.SyncModelCache(ctx, syncCache, "ci-sync-model", timeoutFetcher,
		litertlm.WithModelSyncLib(libDir),
	)
	if err != nil {
		t.Fatalf("SyncModelCache offline fallback: %v", err)
	}
	if offlinePath != cachedPath {
		t.Errorf("offline fallback path = %q, want %q", offlinePath, cachedPath)
	}
}
