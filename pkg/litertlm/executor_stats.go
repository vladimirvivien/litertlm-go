package litertlm

import (
	"bytes"
	"encoding/json"
	"maps"
	"math"
	"strings"
)

// Turn finish reason strings emitted by LiteRT-LM C API 1.2.0+.
// Callers should treat any unrecognized value as the end of the turn.
const (
	FinishReasonStop      = "stop"
	FinishReasonMaxTokens = "max_tokens"
	FinishReasonAppended  = "appended"
)

// ExecutorStats holds executor-reported metrics and microsecond latencies for
// a completed turn. Metric and latency keys depend on the executor and may
// change across runtime versions.
type ExecutorStats struct {
	ModuleName  string
	Metrics     map[string]float64
	LatenciesUs map[string]int64
	Substats    []ExecutorStats
}

// Clone returns a deep copy of s, or nil when s is nil.
func (s *ExecutorStats) Clone() *ExecutorStats {
	if s == nil {
		return nil
	}
	return new(cloneExecutorStatsValue(*s))
}

func cloneExecutorStatsValue(s ExecutorStats) ExecutorStats {
	out := ExecutorStats{
		ModuleName:  s.ModuleName,
		Metrics:     maps.Clone(s.Metrics),
		LatenciesUs: maps.Clone(s.LatenciesUs),
	}
	if len(s.Substats) > 0 {
		out.Substats = make([]ExecutorStats, len(s.Substats))
		for i, sub := range s.Substats {
			out.Substats[i] = cloneExecutorStatsValue(sub)
		}
	}
	return out
}

func parseExecutorStatsJSON(raw []byte) *ExecutorStats {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil
	}
	return new(decodeExecutorStatsMap(obj))
}

func parseExecutorStatsString(raw string) *ExecutorStats {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	return parseExecutorStatsJSON([]byte(trimmed))
}

func decodeExecutorStatsMap(obj map[string]any) ExecutorStats {
	var stats ExecutorStats
	if name, ok := obj["module_name"].(string); ok {
		stats.ModuleName = name
	}
	if rawMetrics, ok := obj["metrics"].(map[string]any); ok {
		for k, v := range rawMetrics {
			num, ok := v.(json.Number)
			if !ok {
				continue
			}
			f, err := num.Float64()
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				continue
			}
			if stats.Metrics == nil {
				stats.Metrics = make(map[string]float64, len(rawMetrics))
			}
			stats.Metrics[k] = f
		}
	}
	if rawLatencies, ok := obj["latencies_us"].(map[string]any); ok {
		for k, v := range rawLatencies {
			num, ok := v.(json.Number)
			if !ok {
				continue
			}
			i, err := num.Int64()
			if err != nil {
				continue
			}
			if stats.LatenciesUs == nil {
				stats.LatenciesUs = make(map[string]int64, len(rawLatencies))
			}
			stats.LatenciesUs[k] = i
		}
	}
	if rawSubs, ok := obj["substats"].([]any); ok {
		for _, item := range rawSubs {
			subMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			stats.Substats = append(stats.Substats, decodeExecutorStatsMap(subMap))
		}
	}
	return stats
}
