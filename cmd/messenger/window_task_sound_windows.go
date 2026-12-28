//go:build windows

package main

import (
	"runtime"
	"sync/atomic"
	"unsafe"

	"github.com/kolotiloff/agent-messenger/internal/localui"
	"golang.org/x/sys/windows"
)

const (
	soundNoDefault = 0x0002
	soundMemory    = 0x0004
)

var (
	winPlaySound    = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")
	taskSoundActive atomic.Bool
)

func playTaskSound(kind string) bool {
	if taskSoundActive.Load() {
		return false
	}
	wave := localui.TaskSoundAsset(kind)
	if len(wave) == 0 || !taskSoundActive.CompareAndSwap(false, true) {
		return false
	}
	// Play synchronously off the WebView thread so WinMM can finish reading
	// the buffer before Go reclaims it.
	go func() {
		defer taskSoundActive.Store(false)
		if winPlaySound.Find() == nil {
			_, _, _ = winPlaySound.Call(uintptr(unsafe.Pointer(&wave[0])), 0, soundMemory|soundNoDefault)
			runtime.KeepAlive(wave)
		}
	}()
	return true
}
