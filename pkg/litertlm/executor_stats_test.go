package litertlm

import "testing"

func TestParseExecutorStats(t *testing.T) {
	t.Run("full nested object", func(t *testing.T) {
		raw := `{
			"module_name": "LLM",
			"metrics": {"plain_steps": 3, "acceptance_rate": 0.75},
			"latencies_us": {"plain_step_time": 51234, "total_us": 100000},
			"substats": [
				{
					"module_name": "MTP",
					"metrics": {"accepted": 2},
					"latencies_us": {"draft_us": 4500}
				}
			],
			"future_field": "ignored"
		}`
		got := parseExecutorStatsString(raw)
		if got == nil {
			t.Fatal("parseExecutorStatsString returned nil")
		}
		if got.ModuleName != "LLM" {
			t.Errorf("ModuleName = %q, want LLM", got.ModuleName)
		}
		if got.Metrics["plain_steps"] != 3 || got.Metrics["acceptance_rate"] != 0.75 {
			t.Errorf("Metrics = %v", got.Metrics)
		}
		if got.LatenciesUs["plain_step_time"] != 51234 || got.LatenciesUs["total_us"] != 100000 {
			t.Errorf("LatenciesUs = %v", got.LatenciesUs)
		}
		if len(got.Substats) != 1 || got.Substats[0].ModuleName != "MTP" || got.Substats[0].Metrics["accepted"] != 2 || got.Substats[0].LatenciesUs["draft_us"] != 4500 {
			t.Errorf("Substats = %+v", got.Substats)
		}
	})

	t.Run("empty null malformed non-object return nil", func(t *testing.T) {
		for _, raw := range []string{"", "   ", "null", "{bad", "[1,2,3]", `"str"`, "123"} {
			if got := parseExecutorStatsString(raw); got != nil {
				t.Errorf("parseExecutorStatsString(%q) = %+v, want nil", raw, got)
			}
		}
		if got := parseExecutorStatsJSON(nil); got != nil {
			t.Errorf("parseExecutorStatsJSON(nil) = %+v, want nil", got)
		}
	})

	t.Run("leniently skips mismatched and overflowing values", func(t *testing.T) {
		raw := `{
			"module_name": 42,
			"metrics": {
				"ok": 1.5,
				"bool": true,
				"str": "nope",
				"arr": [1],
				"obj": {},
				"nil": null,
				"overflow": 1e309
			},
			"latencies_us": {
				"ok": 10,
				"float": 12.5,
				"bool": false,
				"str": "99",
				"huge": 999999999999999999999999999
			},
			"substats": ["bad", 7, null, {"module_name": "ok-sub"}]
		}`
		got := parseExecutorStatsString(raw)
		if got == nil {
			t.Fatal("expected non-nil ExecutorStats")
		}
		if got.ModuleName != "" {
			t.Errorf("ModuleName = %q, want empty", got.ModuleName)
		}
		if len(got.Metrics) != 1 || got.Metrics["ok"] != 1.5 {
			t.Errorf("Metrics = %v, want {ok:1.5}", got.Metrics)
		}
		if len(got.LatenciesUs) != 1 || got.LatenciesUs["ok"] != 10 {
			t.Errorf("LatenciesUs = %v, want {ok:10}", got.LatenciesUs)
		}
		if len(got.Substats) != 1 || got.Substats[0].ModuleName != "ok-sub" {
			t.Errorf("Substats = %+v, want single ok-sub", got.Substats)
		}
	})

	t.Run("empty maps remain nil", func(t *testing.T) {
		got := parseExecutorStatsString(`{"module_name":"LLM","metrics":{"bad":true},"latencies_us":{"bad":1.5},"substats":["skip"]}`)
		if got == nil {
			t.Fatal("expected non-nil ExecutorStats")
		}
		if got.Metrics != nil || got.LatenciesUs != nil || got.Substats != nil {
			t.Errorf("expected nil maps/slices when all entries skipped, got %+v", got)
		}
	})
}

func TestExecutorStats_Clone(t *testing.T) {
	var nilStats *ExecutorStats
	if nilStats.Clone() != nil {
		t.Error("nil.Clone() should return nil")
	}

	orig := &ExecutorStats{
		ModuleName:  "LLM",
		Metrics:     map[string]float64{"steps": 2},
		LatenciesUs: map[string]int64{"t": 100},
		Substats: []ExecutorStats{{
			ModuleName:  "MTP",
			Metrics:     map[string]float64{"draft": 1},
			LatenciesUs: map[string]int64{"d": 20},
		}},
	}
	cloned := orig.Clone()
	cloned.Metrics["steps"] = 99
	cloned.LatenciesUs["t"] = 999
	cloned.Substats[0].Metrics["draft"] = 55
	cloned.Substats[0].LatenciesUs["d"] = 777

	if orig.Metrics["steps"] != 2 || orig.LatenciesUs["t"] != 100 || orig.Substats[0].Metrics["draft"] != 1 || orig.Substats[0].LatenciesUs["d"] != 20 {
		t.Errorf("Clone mutation leaked into orig: %+v", orig)
	}
}
