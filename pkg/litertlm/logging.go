package litertlm

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"unsafe"
)

var missingLogLevelWarnOnce sync.Once

// SetMinLogLevel sets the process-global minimum severity LiteRT-LM
// will emit. Pass any of LogVerbose, LogDebug, LogInfo, LogWarning,
// LogError, LogFatal, or LogQuiet. On successful Load, the wrapper sets the
// default floor to LogError unless SetMinLogLevel was called beforehand;
// examples in this module typically call SetMinLogLevel(LogQuiet) before
// Load / New to silence loader and executor chatter.
//
// May be called before the LiteRT-LM library has been loaded. The value is
// buffered and applied when Load completes.
//
// If the loaded library does not export litert_lm_set_min_log_level, the
// request is dropped with a single warning to stderr and the engine retains
// its previous threshold.
func SetMinLogLevel(level LogLevel) {
	if !rt.setPendingLogLevelIfUnloaded(level) {
		return
	}
	applyLogLevel(level)
}

// applyLogLevel invokes the C-side setter, checks C status, and logs a single
// warning to stderr when the symbol is unavailable in the loaded library.
func applyLogLevel(level LogLevel) {
	lv := int32(level)
	err := callStatus(setMinLogLevelFunc, "set_min_log_level", unsafe.Pointer(&lv))
	if err == nil {
		return
	}
	if errors.Is(err, ErrUnimplemented) {
		missingLogLevelWarnOnce.Do(func() {
			fmt.Fprintf(os.Stderr, "litertlm: SetMinLogLevel(%s) dropped: %v\n", level, err)
		})
		return
	}
	fmt.Fprintf(os.Stderr, "litertlm: SetMinLogLevel(%s) failed: %v\n", level, err)
}
