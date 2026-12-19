package litertlm

import (
	"errors"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/ffi"
)

func TestStreamTrampoline_OpaqueChunk(t *testing.T) {
	isFinalCb := purego.NewCallback(func(chunk uintptr, out *uint8) uintptr {
		if chunk == 0x10 {
			*out = 0
		} else {
			*out = 1
		}
		return uintptr(StatusOk)
	})
	textBytes := append([]byte("hello "), 0)
	textCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		if chunk == 0x10 {
			*out = &textBytes[0]
		} else {
			*out = nil
		}
		return uintptr(StatusOk)
	})
	errBytes := append([]byte("stream aborted"), 0)
	errCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		if chunk == 0x20 {
			*out = &errBytes[0]
		} else {
			*out = nil
		}
		return uintptr(StatusOk)
	})

	var cif ffi.Cif
	if st := ffi.PrepCif(&cif, ffi.DefaultAbi, 2, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); st != ffi.OK {
		t.Fatalf("PrepCif: %v", st)
	}

	origFinal := streamChunkIsFinalFunc
	origText := streamChunkGetTextFunc
	origErr := streamChunkGetErrorFunc
	origStatus := streamChunkGetStatusCodeFunc
	origFinish := streamChunkGetFinishReasonFunc
	origStats := streamChunkGetExecutorStatsJSONFunc
	t.Cleanup(func() {
		streamChunkIsFinalFunc = origFinal
		streamChunkGetTextFunc = origText
		streamChunkGetErrorFunc = origErr
		streamChunkGetStatusCodeFunc = origStatus
		streamChunkGetFinishReasonFunc = origFinish
		streamChunkGetExecutorStatsJSONFunc = origStats
	})

	makeBound := func(name string, addr uintptr) *lazyFun {
		lf := &lazyFun{
			name: name,
			ret:  &ffi.TypeSint32,
			args: []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer},
			fun:  ffi.Fun{Addr: addr, Cif: &cif},
		}
		lf.once.Do(func() {})
		return lf
	}
	makeMissing := func(name string) *lazyFun {
		lf := &lazyFun{name: name, ret: &ffi.TypeSint32, args: argsPtrPtr, err: errors.New("missing symbol")}
		lf.once.Do(func() {})
		return lf
	}
	streamChunkIsFinalFunc = makeBound("litert_lm_stream_chunk_is_final", isFinalCb)
	streamChunkGetTextFunc = makeBound("litert_lm_stream_chunk_get_text", textCb)
	streamChunkGetErrorFunc = makeBound("litert_lm_stream_chunk_get_error", errCb)
	streamChunkGetStatusCodeFunc = makeMissing("litert_lm_stream_chunk_get_status_code")
	streamChunkGetFinishReasonFunc = makeMissing("litert_lm_stream_chunk_get_finish_reason")
	streamChunkGetExecutorStatsJSONFunc = makeMissing("litert_lm_stream_chunk_get_executor_stats_json")

	var got []StreamChunk
	id := streamRegistry.Register(func(sc StreamChunk) {
		got = append(got, sc)
	})
	defer streamRegistry.Unregister(id)

	streamTrampoline(id, 0x10)
	streamTrampoline(id, 0x20)

	if len(got) != 2 {
		t.Fatalf("received %d chunks, want 2", len(got))
	}
	if got[0].Text != "hello " || got[0].Final || got[0].Err != nil {
		t.Errorf("chunk 0 = %+v, want {Text:\"hello \" Final:false Err:nil}", got[0])
	}
	if got[1].Text != "" || !got[1].Final || !errors.Is(got[1].Err, ErrUnknown) {
		t.Errorf("chunk 1 = %+v, want final ErrUnknown", got[1])
	}
	var cerr *CError
	if !errors.As(got[1].Err, &cerr) || !strings.Contains(cerr.Error(), "stream aborted") {
		t.Errorf("chunk 1 err = %v, want *CError mentioning stream aborted", got[1].Err)
	}
	_ = unsafe.Pointer(&textBytes[0])
	_ = unsafe.Pointer(&errBytes[0])
}

func TestCallbackRegistry_RegisterLookupUnregister(t *testing.T) {
	var reg callbackRegistry[string]
	id1 := reg.Register("first")
	id2 := reg.Register("second")
	if id1 == id2 {
		t.Fatalf("expected distinct callback IDs, got %d", id1)
	}
	if v, ok := reg.Lookup(id1); !ok || v != "first" {
		t.Errorf("Lookup(%d) = (%q, %v), want (first, true)", id1, v, ok)
	}
	reg.Unregister(id1)
	if _, ok := reg.Lookup(id1); ok {
		t.Errorf("Lookup(%d) succeeded after Unregister", id1)
	}
	if v, ok := reg.Lookup(id2); !ok || v != "second" {
		t.Errorf("Lookup(%d) = (%q, %v), want (second, true)", id2, v, ok)
	}
}

func TestRunStream_DoubleFinalDoesNotPanic(t *testing.T) {
	var received []StreamChunk
	err := runStream("test_double_final", func(sc StreamChunk) {
		received = append(received, sc)
	}, func(_, cbData uintptr) error {
		cb, ok := streamRegistry.Lookup(cbData)
		if !ok {
			t.Fatal("callback missing")
		}
		cb(StreamChunk{Text: "end-1", Final: true})
		cb(StreamChunk{Text: "end-2", Final: true})
		return nil
	})
	if err != nil {
		t.Fatalf("runStream failed: %v", err)
	}
	if len(received) != 2 {
		t.Errorf("got %d chunks, want 2", len(received))
	}
}

func TestStreamTrampoline_RecoversPanic(t *testing.T) {
	isFinalCb := purego.NewCallback(func(chunk uintptr, out *uint8) uintptr {
		*out = 1
		return uintptr(StatusOk)
	})
	noopPtrCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		*out = nil
		return uintptr(StatusOk)
	})
	var cif ffi.Cif
	if st := ffi.PrepCif(&cif, ffi.DefaultAbi, 2, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); st != ffi.OK {
		t.Fatalf("PrepCif: %v", st)
	}
	origFinal, origText, origErr := streamChunkIsFinalFunc, streamChunkGetTextFunc, streamChunkGetErrorFunc
	origStatus, origFinish, origStats := streamChunkGetStatusCodeFunc, streamChunkGetFinishReasonFunc, streamChunkGetExecutorStatsJSONFunc
	t.Cleanup(func() {
		streamChunkIsFinalFunc, streamChunkGetTextFunc, streamChunkGetErrorFunc = origFinal, origText, origErr
		streamChunkGetStatusCodeFunc, streamChunkGetFinishReasonFunc, streamChunkGetExecutorStatsJSONFunc = origStatus, origFinish, origStats
	})
	makeBound := func(name string, addr uintptr) *lazyFun {
		lf := &lazyFun{name: name, ret: &ffi.TypeSint32, args: argsPtrPtr, fun: ffi.Fun{Addr: addr, Cif: &cif}}
		lf.once.Do(func() {})
		return lf
	}
	makeMissing := func(name string) *lazyFun {
		lf := &lazyFun{name: name, ret: &ffi.TypeSint32, args: argsPtrPtr, err: errors.New("missing symbol")}
		lf.once.Do(func() {})
		return lf
	}
	streamChunkIsFinalFunc = makeBound("is_final", isFinalCb)
	streamChunkGetTextFunc = makeBound("get_text", noopPtrCb)
	streamChunkGetErrorFunc = makeBound("get_err", noopPtrCb)
	streamChunkGetStatusCodeFunc = makeMissing("get_status")
	streamChunkGetFinishReasonFunc = makeMissing("get_finish")
	streamChunkGetExecutorStatsJSONFunc = makeMissing("get_stats")

	id := streamRegistry.Register(func(StreamChunk) { panic("boom in stream callback") })
	defer streamRegistry.Unregister(id)

	// Must not panic across C ABI boundary.
	streamTrampoline(id, 0x10)
}

func TestStreamTrampoline_CAPI120MetadataAndStatus(t *testing.T) {
	isFinalCb := purego.NewCallback(func(chunk uintptr, out *uint8) uintptr {
		*out = 1
		return uintptr(StatusOk)
	})
	noopPtrCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		*out = nil
		return uintptr(StatusOk)
	})
	errBytes := append([]byte("cancelled by caller"), 0)
	errCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		if chunk == 0x20 || chunk == 0x21 {
			*out = &errBytes[0]
		} else {
			*out = nil
		}
		return uintptr(StatusOk)
	})
	statusCb := purego.NewCallback(func(chunk uintptr, out *int32) uintptr {
		switch chunk {
		case 0x20:
			*out = int32(StatusCancelled)
		case 0x21:
			*out = int32(StatusResourceExhausted)
		default:
			*out = int32(StatusOk)
		}
		return uintptr(StatusOk)
	})
	finishBytes := append([]byte(FinishReasonStop), 0)
	finishCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		if chunk == 0x10 {
			*out = &finishBytes[0]
		} else {
			*out = nil
		}
		return uintptr(StatusOk)
	})
	statsBytes := append([]byte(`{"module_name":"LLM","metrics":{"plain_steps":1}}`), 0)
	statsCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		if chunk == 0x10 {
			*out = &statsBytes[0]
		} else {
			*out = nil
		}
		return uintptr(StatusOk)
	})

	var cif ffi.Cif
	if st := ffi.PrepCif(&cif, ffi.DefaultAbi, 2, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); st != ffi.OK {
		t.Fatalf("PrepCif: %v", st)
	}
	origFinal, origText, origErr := streamChunkIsFinalFunc, streamChunkGetTextFunc, streamChunkGetErrorFunc
	origStatus, origFinish, origStats := streamChunkGetStatusCodeFunc, streamChunkGetFinishReasonFunc, streamChunkGetExecutorStatsJSONFunc
	t.Cleanup(func() {
		streamChunkIsFinalFunc, streamChunkGetTextFunc, streamChunkGetErrorFunc = origFinal, origText, origErr
		streamChunkGetStatusCodeFunc, streamChunkGetFinishReasonFunc, streamChunkGetExecutorStatsJSONFunc = origStatus, origFinish, origStats
	})
	makeBound := func(name string, addr uintptr) *lazyFun {
		lf := &lazyFun{name: name, ret: &ffi.TypeSint32, args: argsPtrPtr, fun: ffi.Fun{Addr: addr, Cif: &cif}}
		lf.once.Do(func() {})
		return lf
	}
	streamChunkIsFinalFunc = makeBound("is_final", isFinalCb)
	streamChunkGetTextFunc = makeBound("get_text", noopPtrCb)
	streamChunkGetErrorFunc = makeBound("get_err", errCb)
	streamChunkGetStatusCodeFunc = makeBound("get_status", statusCb)
	streamChunkGetFinishReasonFunc = makeBound("get_finish", finishCb)
	streamChunkGetExecutorStatsJSONFunc = makeBound("get_stats", statsCb)

	var got []StreamChunk
	id := streamRegistry.Register(func(sc StreamChunk) {
		got = append(got, sc)
	})
	defer streamRegistry.Unregister(id)

	streamTrampoline(id, 0x10)
	streamTrampoline(id, 0x20)
	streamTrampoline(id, 0x21)
	streamTrampoline(id, 0x30)

	if len(got) != 4 {
		t.Fatalf("got %d chunks, want 4", len(got))
	}
	if !got[0].Final || got[0].Err != nil || got[0].FinishReason != FinishReasonStop || got[0].ExecutorStatsJSON == "" {
		t.Errorf("chunk 0 = %+v, want final with stop and stats", got[0])
	}
	if !errors.Is(got[1].Err, ErrCancelled) || got[1].FinishReason != "" || got[1].ExecutorStatsJSON != "" {
		t.Errorf("chunk 1 = %+v, want ErrCancelled with empty metadata", got[1])
	}
	if !errors.Is(got[2].Err, ErrResourceExhausted) {
		t.Errorf("chunk 2 err = %v, want ErrResourceExhausted", got[2].Err)
	}
	// Ensure pooled frame fields are cleared between calls.
	if got[3].FinishReason != "" || got[3].ExecutorStatsJSON != "" || got[3].Err != nil {
		t.Errorf("chunk 3 = %+v, expected cleared pooled frame fields", got[3])
	}
	_ = unsafe.Pointer(&errBytes[0])
	_ = unsafe.Pointer(&finishBytes[0])
	_ = unsafe.Pointer(&statsBytes[0])
}

func BenchmarkStreamTrampoline(b *testing.B) {
	isFinalCb := purego.NewCallback(func(chunk uintptr, out *uint8) uintptr {
		*out = 0
		return uintptr(StatusOk)
	})
	textBytes := append([]byte(`{"content":[{"type":"text","text":"tok"}]}`), 0)
	textCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		*out = &textBytes[0]
		return uintptr(StatusOk)
	})
	errCb := purego.NewCallback(func(chunk uintptr, out **byte) uintptr {
		*out = nil
		return uintptr(StatusOk)
	})
	var cif ffi.Cif
	if st := ffi.PrepCif(&cif, ffi.DefaultAbi, 2, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); st != ffi.OK {
		b.Fatalf("PrepCif: %v", st)
	}
	origFinal, origText, origErr := streamChunkIsFinalFunc, streamChunkGetTextFunc, streamChunkGetErrorFunc
	origStatus, origFinish, origStats := streamChunkGetStatusCodeFunc, streamChunkGetFinishReasonFunc, streamChunkGetExecutorStatsJSONFunc
	b.Cleanup(func() {
		streamChunkIsFinalFunc, streamChunkGetTextFunc, streamChunkGetErrorFunc = origFinal, origText, origErr
		streamChunkGetStatusCodeFunc, streamChunkGetFinishReasonFunc, streamChunkGetExecutorStatsJSONFunc = origStatus, origFinish, origStats
	})
	makeBound := func(name string, addr uintptr) *lazyFun {
		lf := &lazyFun{name: name, ret: &ffi.TypeSint32, args: argsPtrPtr, fun: ffi.Fun{Addr: addr, Cif: &cif}}
		lf.once.Do(func() {})
		return lf
	}
	streamChunkIsFinalFunc = makeBound("is_final", isFinalCb)
	streamChunkGetTextFunc = makeBound("get_text", textCb)
	streamChunkGetErrorFunc = makeBound("get_err", errCb)
	streamChunkGetStatusCodeFunc = makeBound("get_status", errCb)
	streamChunkGetFinishReasonFunc = makeBound("get_finish", errCb)
	streamChunkGetExecutorStatsJSONFunc = makeBound("get_stats", errCb)

	id := streamRegistry.Register(func(StreamChunk) {})
	b.Cleanup(func() { streamRegistry.Unregister(id) })

	b.ReportAllocs()
	for b.Loop() {
		streamTrampoline(id, 0x10)
	}
}
