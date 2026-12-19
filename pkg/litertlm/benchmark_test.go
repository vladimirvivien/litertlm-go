package litertlm

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/ffi"
)

func TestSeconds(t *testing.T) {
	cases := []struct {
		in   float64
		want time.Duration
	}{
		{0, 0},
		{1, time.Second},
		{0.5, 500 * time.Millisecond},
		{0.001, time.Millisecond},
		{2.5, 2500 * time.Millisecond},
		{0.0000000016, 2 * time.Nanosecond},
		{math.NaN(), 0},
		{math.Inf(1), 0},
		{math.Inf(-1), 0},
	}
	for _, tc := range cases {
		if got := seconds(tc.in); got != tc.want {
			t.Errorf("seconds(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestSnapshotBenchmark_ZeroHandle(t *testing.T) {
	if got := BenchmarkInfo(0).Snapshot(); got != nil {
		t.Errorf("snapshot of zero handle = %v, want nil", got)
	}
	if got := BenchmarkInfo(0).InitToFirstTokenTime(); got != 0 {
		t.Errorf("InitToFirstTokenTime(0) = %v, want 0", got)
	}
}

func TestBenchmarkInfo_InitToFirstTokenTimeAndFallback(t *testing.T) {
	orig := benchmarkInfoGetInitToFirstTokenTimeInSecondFunc
	t.Cleanup(func() { benchmarkInfoGetInitToFirstTokenTimeInSecondFunc = orig })

	cb := purego.NewCallback(func(h uintptr, out *float64) uintptr {
		*out = 1.25
		return uintptr(StatusOk)
	})
	var cif ffi.Cif
	if st := ffi.PrepCif(&cif, ffi.DefaultAbi, 2, &ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer); st != ffi.OK {
		t.Fatalf("PrepCif: %v", st)
	}
	bound := &lazyFun{
		name: "litert_lm_benchmark_info_get_init_to_first_token_time_in_second",
		ret:  &ffi.TypeSint32,
		args: argsPtrPtr,
		fun:  ffi.Fun{Addr: cb, Cif: &cif},
	}
	bound.once.Do(func() {})
	benchmarkInfoGetInitToFirstTokenTimeInSecondFunc = bound

	if got := BenchmarkInfo(1).InitToFirstTokenTime(); got != 1.25 {
		t.Errorf("InitToFirstTokenTime() = %v, want 1.25", got)
	}
	if got := seconds(BenchmarkInfo(1).InitToFirstTokenTime()); got != 1250*time.Millisecond {
		t.Errorf("seconds(InitToFirstTokenTime()) = %v, want 1.25s", got)
	}

	missing := &lazyFun{
		name: "litert_lm_benchmark_info_get_init_to_first_token_time_in_second",
		ret:  &ffi.TypeSint32,
		args: argsPtrPtr,
		err:  errors.New("missing symbol"),
	}
	missing.once.Do(func() {})
	benchmarkInfoGetInitToFirstTokenTimeInSecondFunc = missing
	if got := BenchmarkInfo(1).InitToFirstTokenTime(); got != 0 {
		t.Errorf("missing InitToFirstTokenTime() = %v, want 0", got)
	}
}

func TestBenchmarkStruct_PerTurnSlicesAlignWithCounts(t *testing.T) {
	// Fixture mimicking what BenchmarkInfo.Snapshot would build: per-turn
	// slices sized to PrefillTurns / DecodeTurns and aligned by index.
	b := &Benchmark{
		TimeToFirstToken:    150 * time.Millisecond,
		TotalInitTime:       2 * time.Second,
		PrefillTurns:        2,
		DecodeTurns:         3,
		PrefillTokenCounts:  []int{16, 32},
		DecodeTokenCounts:   []int{50, 75, 100},
		PrefillTokensPerSec: []float64{300.0, 305.0},
		DecodeTokensPerSec:  []float64{20.0, 21.0, 22.0},
	}
	if len(b.PrefillTokenCounts) != b.PrefillTurns {
		t.Errorf("PrefillTokenCounts len = %d, want %d", len(b.PrefillTokenCounts), b.PrefillTurns)
	}
	if len(b.DecodeTokensPerSec) != b.DecodeTurns {
		t.Errorf("DecodeTokensPerSec len = %d, want %d", len(b.DecodeTokensPerSec), b.DecodeTurns)
	}
}

func TestResponse_Benchmark(t *testing.T) {
	r := &Response{}
	if r.Benchmark() != nil {
		t.Errorf("default Benchmark() = %v, want nil", r.Benchmark())
	}
	want := &Benchmark{TotalInitTime: time.Second}
	r.bench = want
	if r.Benchmark() != want {
		t.Errorf("Benchmark() did not return the assigned value")
	}
	var nilResp *Response
	if nilResp.Benchmark() != nil {
		t.Errorf("nil Response Benchmark() should be nil")
	}
}

func TestBenchmark_RollupHelpers(t *testing.T) {
	var nilBench *Benchmark
	if got := nilBench.TotalPrefillTokens(); got != 0 {
		t.Errorf("nil TotalPrefillTokens() = %d, want 0", got)
	}
	if got := nilBench.TotalDecodeTokens(); got != 0 {
		t.Errorf("nil TotalDecodeTokens() = %d, want 0", got)
	}
	if got := nilBench.LastPrefillTokensPerSec(); got != 0 {
		t.Errorf("nil LastPrefillTokensPerSec() = %v, want 0", got)
	}
	if got := nilBench.LastDecodeTokensPerSec(); got != 0 {
		t.Errorf("nil LastDecodeTokensPerSec() = %v, want 0", got)
	}

	empty := &Benchmark{}
	if empty.TotalPrefillTokens() != 0 || empty.TotalDecodeTokens() != 0 ||
		empty.LastPrefillTokensPerSec() != 0 || empty.LastDecodeTokensPerSec() != 0 {
		t.Errorf("empty Benchmark rollups should all be zero: %+v", empty)
	}

	b := &Benchmark{
		PrefillTokenCounts:  []int{16, 32, 8},
		DecodeTokenCounts:   []int{50, 75},
		PrefillTokensPerSec: []float64{300.0, 320.5},
		DecodeTokensPerSec:  []float64{20.0, 24.25},
	}
	if got := b.TotalPrefillTokens(); got != 56 {
		t.Errorf("TotalPrefillTokens() = %d, want 56", got)
	}
	if got := b.TotalDecodeTokens(); got != 125 {
		t.Errorf("TotalDecodeTokens() = %d, want 125", got)
	}
	if got := b.LastPrefillTokensPerSec(); got != 320.5 {
		t.Errorf("LastPrefillTokensPerSec() = %v, want 320.5", got)
	}
	if got := b.LastDecodeTokensPerSec(); got != 24.25 {
		t.Errorf("LastDecodeTokensPerSec() = %v, want 24.25", got)
	}
}

func TestChat_BenchmarkGuards(t *testing.T) {
	var nilChat *Chat
	if _, err := nilChat.Benchmark(); err == nil {
		t.Error("nil Chat.Benchmark() should return an error")
	}

	closed := &Chat{closed: true, benchmarkEnabled: true}
	if _, err := closed.Benchmark(); err == nil {
		t.Error("closed Chat.Benchmark() should return an error")
	}

	disabled := &Chat{conv: Conversation(1), benchmarkEnabled: false}
	b, err := disabled.Benchmark()
	if err != nil || b != nil {
		t.Errorf("disabled Chat.Benchmark() = (%v, %v), want (nil, nil)", b, err)
	}
}
