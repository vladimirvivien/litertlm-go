package litertlm

import (
	"math"
	"time"
)

// Benchmark is a pure-Go snapshot of a BenchmarkInfo handle. Time
// fields use time.Duration; per-turn slices are sized from the
// recorded turn counts.
type Benchmark struct {
	TimeToFirstToken    time.Duration
	TotalInitTime       time.Duration
	InitToFirstToken    time.Duration
	MaxNumTokens        int
	PrefillTurns        int
	DecodeTurns         int
	PrefillTokenCounts  []int
	DecodeTokenCounts   []int
	PrefillTokensPerSec []float64
	DecodeTokensPerSec  []float64
}

// TotalPrefillTokens returns the sum of prefill token counts across all
// recorded turns, or 0 when b is nil.
func (b *Benchmark) TotalPrefillTokens() int {
	if b == nil {
		return 0
	}
	total := 0
	for _, n := range b.PrefillTokenCounts {
		total += n
	}
	return total
}

// TotalDecodeTokens returns the sum of decode token counts across all
// recorded turns, or 0 when b is nil.
func (b *Benchmark) TotalDecodeTokens() int {
	if b == nil {
		return 0
	}
	total := 0
	for _, n := range b.DecodeTokenCounts {
		total += n
	}
	return total
}

// LastPrefillTokensPerSec returns the most recent turn's prefill throughput,
// or 0 when b is nil or no prefill turns were recorded.
func (b *Benchmark) LastPrefillTokensPerSec() float64 {
	if b == nil || len(b.PrefillTokensPerSec) == 0 {
		return 0
	}
	return b.PrefillTokensPerSec[len(b.PrefillTokensPerSec)-1]
}

// LastDecodeTokensPerSec returns the most recent turn's decode throughput,
// or 0 when b is nil or no decode turns were recorded.
func (b *Benchmark) LastDecodeTokensPerSec() float64 {
	if b == nil || len(b.DecodeTokensPerSec) == 0 {
		return 0
	}
	return b.DecodeTokensPerSec[len(b.DecodeTokensPerSec)-1]
}

// Snapshot walks b's getters and returns a pure-Go copy.
// Caller still owns b and must Delete() it. Returns nil for the
// zero handle.
func (b BenchmarkInfo) Snapshot() *Benchmark {
	if b == 0 {
		return nil
	}
	prefillTurns := b.NumPrefillTurns()
	decodeTurns := b.NumDecodeTurns()

	out := &Benchmark{
		TimeToFirstToken:    seconds(b.TimeToFirstToken()),
		TotalInitTime:       seconds(b.TotalInitTime()),
		InitToFirstToken:    seconds(b.InitToFirstTokenTime()),
		MaxNumTokens:        b.MaxNumTokens(),
		PrefillTurns:        prefillTurns,
		DecodeTurns:         decodeTurns,
		PrefillTokenCounts:  make([]int, prefillTurns),
		DecodeTokenCounts:   make([]int, decodeTurns),
		PrefillTokensPerSec: make([]float64, prefillTurns),
		DecodeTokensPerSec:  make([]float64, decodeTurns),
	}
	for i := range prefillTurns {
		out.PrefillTokenCounts[i] = b.PrefillTokenCount(i)
		out.PrefillTokensPerSec[i] = b.PrefillTokensPerSec(i)
	}
	for i := range decodeTurns {
		out.DecodeTokenCounts[i] = b.DecodeTokenCount(i)
		out.DecodeTokensPerSec[i] = b.DecodeTokensPerSec(i)
	}
	return out
}

func seconds(s float64) time.Duration {
	if math.IsNaN(s) || math.IsInf(s, 0) {
		return 0
	}
	return time.Duration(math.Round(s * float64(time.Second)))
}

// Delete releases a BenchmarkInfo handle.
func (b BenchmarkInfo) Delete() { deleteHandle(b, benchmarkInfoDeleteFunc) }

// TimeToFirstToken returns the prefill + first decode time, in seconds. Per
// the C-header contract, this does NOT include one-time initialisation.
func (b BenchmarkInfo) TimeToFirstToken() float64 {
	return getHandleScalar[BenchmarkInfo, float64](b, benchmarkInfoGetTimeToFirstTokenFunc, "benchmark_info_get_time_to_first_token", 0)
}

// TotalInitTime returns engine creation time in seconds (excluding session
// and conversation creation), or 0 if not reported by the runtime.
func (b BenchmarkInfo) TotalInitTime() float64 {
	return getHandleScalar[BenchmarkInfo, float64](b, benchmarkInfoGetTotalInitTimeInSecondFunc, "benchmark_info_get_total_init_time_in_second", 0)
}

// InitToFirstTokenTime returns the elapsed cold-start time in seconds from
// engine initialization to the first decode step (C API 1.2.0+), or 0 if not
// recorded or unavailable on earlier runtimes.
func (b BenchmarkInfo) InitToFirstTokenTime() float64 {
	return getHandleScalar[BenchmarkInfo, float64](b, benchmarkInfoGetInitToFirstTokenTimeInSecondFunc, "benchmark_info_get_init_to_first_token_time_in_second", 0)
}

// NumPrefillTurns returns the number of recorded prefill turns.
func (b BenchmarkInfo) NumPrefillTurns() int {
	return int(getHandleScalar[BenchmarkInfo, uint64](b, benchmarkInfoGetNumPrefillTurnsFunc, "benchmark_info_get_num_prefill_turns", 0))
}

// NumDecodeTurns returns the number of recorded decode turns.
func (b BenchmarkInfo) NumDecodeTurns() int {
	return int(getHandleScalar[BenchmarkInfo, uint64](b, benchmarkInfoGetNumDecodeTurnsFunc, "benchmark_info_get_num_decode_turns", 0))
}

// PrefillTokenCount returns the prefill token count at turn i.
func (b BenchmarkInfo) PrefillTokenCount(i int) int {
	return int(getHandleScalarAt[BenchmarkInfo, uint64](b, i, benchmarkInfoGetPrefillTokenCountAtFunc, "benchmark_info_get_prefill_token_count_at", 0))
}

// DecodeTokenCount returns the decode token count at turn i.
func (b BenchmarkInfo) DecodeTokenCount(i int) int {
	return int(getHandleScalarAt[BenchmarkInfo, uint64](b, i, benchmarkInfoGetDecodeTokenCountAtFunc, "benchmark_info_get_decode_token_count_at", 0))
}

// PrefillTokensPerSec returns prefill throughput at turn i, in tokens/sec.
func (b BenchmarkInfo) PrefillTokensPerSec(i int) float64 {
	return getHandleScalarAt[BenchmarkInfo, float64](b, i, benchmarkInfoGetPrefillTokensPerSecAtFunc, "benchmark_info_get_prefill_tokens_per_sec_at", 0)
}

// DecodeTokensPerSec returns decode throughput at turn i, in tokens/sec.
func (b BenchmarkInfo) DecodeTokensPerSec(i int) float64 {
	return getHandleScalarAt[BenchmarkInfo, float64](b, i, benchmarkInfoGetDecodeTokensPerSecAtFunc, "benchmark_info_get_decode_tokens_per_sec_at", 0)
}

// MaxNumTokens returns the KV cache token capacity reported by the engine.
func (b BenchmarkInfo) MaxNumTokens() int {
	return int(getHandleScalar[BenchmarkInfo, int32](b, benchmarkInfoGetMaxNumTokensFunc, "benchmark_info_get_max_num_tokens", 0))
}
