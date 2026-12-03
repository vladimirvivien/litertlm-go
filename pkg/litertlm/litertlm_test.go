package litertlm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/ffi"

	"github.com/vladimirvivien/litertlm-go/pkg/loader"
)

func TestLoad_WebGpuSamplerStaleWarning(t *testing.T) {
	oldStderr := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w

	oldLoadAux := loadAuxLibrary
	oldPrepAux := prepAuxSymbol
	oldLoadMainLibVar := loadMainLibVar
	oldLoadFuncsVar := loadFuncsVar
	t.Cleanup(func() {
		loadAuxLibrary = oldLoadAux
		prepAuxSymbol = oldPrepAux
		loadMainLibVar = oldLoadMainLibVar
		loadFuncsVar = oldLoadFuncsVar
		os.Stderr = oldStderr
	})

	loadAuxLibrary = func(path, name string) (ffi.Lib, error) {
		return ffi.Lib{}, nil
	}

	prepAuxSymbol = func(lib ffi.Lib, symbolName string, ret *ffi.Type, args ...*ffi.Type) (ffi.Fun, error) {
		if symbolName == "LiteRtTopKWebGpuSampler_UpdateConfig" {
			return ffi.Fun{}, fmt.Errorf("symbol not found")
		}
		return ffi.Fun{}, nil
	}

	rt.stateMu.Lock()
	oldRealLoaded := rt.realLibraryLoaded
	oldLoadedOnce := rt.loadedOnce
	oldPath := rt.path
	oldPending := rt.pendingLogLevel
	rt.realLibraryLoaded = false
	rt.loadedOnce = false
	rt.pendingLogLevel = new(LogWarning)
	rt.stateMu.Unlock()
	t.Cleanup(func() {
		rt.stateMu.Lock()
		rt.realLibraryLoaded = oldRealLoaded
		rt.loadedOnce = oldLoadedOnce
		rt.path = oldPath
		rt.pendingLogLevel = oldPending
		rt.stateMu.Unlock()
	})

	loadMainLibVar = func(path, backend, libName string) (ffi.Lib, error) {
		return ffi.Lib{}, nil
	}
	loadFuncsVar = func(lib ffi.Lib) {}

	if err := Load("dummy_path", "gpu", "dummy_lib"); err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	_ = w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	got := buf.String()

	expectContain := "stale WebGPU sampler library detected"
	if !strings.Contains(got, expectContain) {
		t.Errorf("captured stderr = %q, want it to contain %q", got, expectContain)
	}
}

func TestMainLibCandidates(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		backend string
		libName string
		want    []string
	}{
		{
			name:    "explicit override",
			goos:    "darwin",
			backend: "cpu",
			libName: "custom_litert",
			want:    []string{"custom_litert"},
		},
		{
			name:    "darwin includes CLiteRTLM_mac and CLiteRTLM",
			goos:    "darwin",
			backend: "cpu",
			want:    []string{"litert-lm", "CLiteRTLM_mac", "CLiteRTLM", "litertlm_c_cpu"},
		},
		{
			name:    "linux cpu omits CLiteRTLM_mac",
			goos:    "linux",
			backend: "cpu",
			want:    []string{"litert-lm", "litertlm_c_cpu"},
		},
		{
			name:    "windows default backend",
			goos:    "windows",
			backend: "",
			want:    []string{"litert-lm", "litertlm_c", "litertlm_c_cpu"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mainLibCandidates(tc.goos, tc.backend, tc.libName)
			if !slices.Equal(got, tc.want) {
				t.Errorf("mainLibCandidates(%q, %q, %q) = %v, want %v", tc.goos, tc.backend, tc.libName, got, tc.want)
			}
		})
	}
}

func TestResolveMainLibDir_DirectoryPrecedence(t *testing.T) {
	envDir := t.TempDir()
	sysDir := t.TempDir()

	// Populate envDir only with secondary candidate, and sysDir with primary candidate.
	// Directory order (envDir > sysDir) must take precedence.
	envFile := loader.LibraryFilename(envDir, "litertlm_c_cpu")
	sysFile := loader.LibraryFilename(sysDir, "litert-lm")
	if err := os.WriteFile(envFile, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sysFile, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := resolveMainLibDir([]string{envDir, sysDir}, []string{"litert-lm", "litertlm_c_cpu"})
	if err != nil {
		t.Fatalf("resolveMainLibDir: %v", err)
	}
	if got != envDir {
		t.Errorf("resolveMainLibDir = %q, want earlier dir %q", got, envDir)
	}
}

func TestLoadMainLib_JoinsAllCandidateErrors(t *testing.T) {
	emptyDir := t.TempDir()
	_, err := loadMainLib(emptyDir, "cpu", "")
	if err == nil {
		t.Fatal("expected error loading from empty dir")
	}
	type unwrapper interface{ Unwrap() []error }
	var u unwrapper
	if !errors.As(err, &u) || len(u.Unwrap()) < 2 {
		t.Errorf("expected errors.Join preserving all candidate failures, got %v", err)
	}
}

func TestMainLibCandidates_PreservesLegacyFilenameFormat(t *testing.T) {
	got := mainLibCandidates("linux", "GPU", "")
	if !slices.Equal(got, []string{"litert-lm", "litertlm_c"}) {
		t.Errorf("got %v, want [litert-lm litertlm_c]", got)
	}
}

func TestApplyLogLevel_StatusAndOnceWarning(t *testing.T) {
	prevFn := setMinLogLevelFunc
	missingLogLevelWarnOnce = sync.Once{}
	t.Cleanup(func() {
		setMinLogLevelFunc = prevFn
		missingLogLevelWarnOnce = sync.Once{}
	})

	var stubStatus atomic.Int32
	stubStatus.Store(int32(StatusUnimplemented))
	cb := purego.NewCallback(func(int32) uintptr {
		return uintptr(stubStatus.Load())
	})
	var cif ffi.Cif
	if st := ffi.PrepCif(&cif, ffi.DefaultAbi, 1, &ffi.TypeSint32, &ffi.TypeSint32); st != ffi.OK {
		t.Fatalf("PrepCif: %v", st)
	}
	lf := &lazyFun{
		name: "litert_lm_set_min_log_level",
		ret:  &ffi.TypeSint32,
		args: []*ffi.Type{&ffi.TypeSint32},
		fun:  ffi.Fun{Addr: cb, Cif: &cif},
	}
	lf.once.Do(func() {})
	setMinLogLevelFunc = lf

	oldStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stderr = w
	defer func() { os.Stderr = oldStderr }()

	applyLogLevel(LogInfo)
	applyLogLevel(LogInfo)
	stubStatus.Store(int32(StatusInvalidArgument))
	applyLogLevel(LogWarning)

	_ = w.Close()
	os.Stderr = oldStderr
	out, _ := io.ReadAll(r)
	_ = r.Close()
	text := string(out)
	if n := strings.Count(text, "dropped:"); n != 1 {
		t.Errorf("expected exactly 1 dropped warning via sync.Once, got %d in %q", n, text)
	}
	if !strings.Contains(text, "failed:") {
		t.Errorf("expected non-ErrUnimplemented failure log in %q", text)
	}
}

func TestWireCancel_RaceSafe(t *testing.T) {
	for range 100 {
		ctx, cancel := context.WithCancel(context.Background())
		var ran atomic.Bool
		stop := wireCancel(ctx, func() {
			ran.Store(true)
		})
		var wg sync.WaitGroup
		wg.Go(cancel)
		wg.Go(stop)
		wg.Wait()
	}
	if stopNil := wireCancel(context.Background(), func() {}); stopNil == nil {
		t.Fatal("expected non-nil stop on non-cancellable ctx")
	} else {
		stopNil()
	}
}

func TestConcurrency_CloseAndChatCloneToolIsolation(t *testing.T) {
	prevClone := conversationCloneFunc
	prevCancel := conversationCancelProcessFunc
	prevDel := conversationDeleteFunc
	t.Cleanup(func() {
		conversationCloneFunc = prevClone
		conversationCancelProcessFunc = prevCancel
		conversationDeleteFunc = prevDel
	})

	cloneCB := purego.NewCallback(func(_ uintptr, out *uintptr) uintptr {
		*out = 0x200
		return uintptr(StatusOk)
	})
	var cloneCif ffi.Cif
	if st := ffi.PrepCif(&cloneCif, ffi.DefaultAbi, 2, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); st != ffi.OK {
		t.Fatalf("PrepCif clone: %v", st)
	}
	cloneLF := &lazyFun{name: "litert_lm_conversation_clone", ret: &ffi.TypeSint32, args: argsPtrPtr, fun: ffi.Fun{Addr: cloneCB, Cif: &cloneCif}}
	cloneLF.once.Do(func() {})
	conversationCloneFunc = cloneLF

	statusCB := purego.NewCallback(func(uintptr) uintptr { return uintptr(StatusOk) })
	var statusCif ffi.Cif
	if st := ffi.PrepCif(&statusCif, ffi.DefaultAbi, 1, &ffi.TypeSint32, &ffi.TypePointer); st != ffi.OK {
		t.Fatalf("PrepCif status: %v", st)
	}
	cancelLF := &lazyFun{name: "litert_lm_conversation_cancel_process", ret: &ffi.TypeSint32, args: argsPtr, fun: ffi.Fun{Addr: statusCB, Cif: &statusCif}}
	cancelLF.once.Do(func() {})
	conversationCancelProcessFunc = cancelLF

	voidCB := purego.NewCallback(func(uintptr) uintptr { return 0 })
	var voidCif ffi.Cif
	if st := ffi.PrepCif(&voidCif, ffi.DefaultAbi, 1, &ffi.TypeVoid, &ffi.TypePointer); st != ffi.OK {
		t.Fatalf("PrepCif void: %v", st)
	}
	delLF := &lazyFun{name: "litert_lm_conversation_delete", ret: &ffi.TypeVoid, args: argsPtr, fun: ffi.Fun{Addr: voidCB, Cif: &voidCif}}
	delLF.once.Do(func() {})
	conversationDeleteFunc = delLF

	ch := &Chat{
		conv:  Conversation(0x100),
		tools: map[string]ToolDefinition{"base": NewRawTool("base", "", nil)},
	}

	cloned, err := ch.Clone()
	if err != nil {
		t.Fatalf("Chat.Clone: %v", err)
	}
	ch.mu.Lock()
	ch.tools["extra"] = NewRawTool("extra", "", nil)
	ch.mu.Unlock()
	if _, leaked := cloned.tools["extra"]; leaked {
		t.Error("Chat.Clone shared tools map with parent")
	}

	c := &Client{closed: true}
	ec := &EmbeddingClient{closed: true}

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_ = c.Close()
			_ = c.Engine()
			_ = c.Settings()
			_, _ = c.Tokenize("hi")
			_ = ec.Close()
			_, _ = ec.Embed(context.Background(), "hi")
			_ = ch.Close()
			_ = cloned.Close()
			_ = ch.Conversation()
			_, _ = ch.Send(context.Background(), "hi")
		})
	}
	wg.Wait()
}
