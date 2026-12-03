package cstr

import (
	"strings"
	"syscall"
	"unsafe"
)

// BytePtrFromString converts a Go string to a C-style null-terminated byte pointer.
func BytePtrFromString(s string) (*byte, error) {
	if strings.IndexByte(s, 0) != -1 {
		return nil, syscall.EINVAL
	}
	buf := make([]byte, len(s)+1)
	copy(buf, s)
	return &buf[0], nil
}

// BytePtrToString converts a C-style null-terminated byte pointer to a Go string.
func BytePtrToString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for ptr := unsafe.Pointer(p); *(*byte)(unsafe.Add(ptr, n)) != 0; n++ {
	}
	if n == 0 {
		return ""
	}
	return string(unsafe.Slice(p, n))
}
