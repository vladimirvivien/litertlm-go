//go:build windows

package loader

import "golang.org/x/sys/windows"

func setDllDir(path string) {
	if path == "" {
		return
	}
	_ = windows.SetDllDirectory(path)
}
