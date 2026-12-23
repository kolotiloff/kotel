//go:build linux

package main

import (
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Exercise the actual permission callbacks without GTK, a display or a device.
func TestGTKMicrophonePermission(t *testing.T) {
	const page = "http://127.0.0.1:14521/"
	current := page
	var request, answer func(uintptr, uintptr, uintptr) uintptr
	var release func(uintptr, uintptr) uintptr
	var pending uintptr
	var enabled bool
	var allowed, denied, dialogs, refs int
	g := &gtkAPI{
		signalConnect: func(_ uintptr, name string, handler, data, notify uintptr, _ int32) uint64 {
			switch name {
			case "permission-request":
				purego.RegisterFunc(&request, handler)
			case "response":
				pending = data
				purego.RegisterFunc(&answer, handler)
				purego.RegisterFunc(&release, notify)
			}
			return 1
		},
		valueInit: func(p unsafe.Pointer, _ uintptr) unsafe.Pointer { return p },
		showAll:   func(uintptr) {},
		destroy:   func(uintptr) { release(pending, 0) },
	}
	m := &gtkMicrophone{
		settings:    func(uintptr) uintptr { return 1 },
		mediaStream: func(_ uintptr, on bool) { enabled = on },
		uri:         func(uintptr) string { return current },
		mediaType:   func() uintptr { return 4 },
		isType:      func(r, _ uintptr) bool { return r != 0 },
		property: func(r uintptr, name string, p unsafe.Pointer) {
			*(*bool)(p) = name == "is-for-audio-device" && r&1 != 0 || name == "is-for-video-device" && r&2 != 0
		},
		boolean:   func(p unsafe.Pointer) bool { return *(*bool)(p) },
		ref:       func(r uintptr) uintptr { refs++; return r },
		unref:     func(uintptr) { refs-- },
		allow:     func(uintptr) { allowed++ },
		deny:      func(uintptr) { denied++ },
		dialog:    func(uintptr, int32, int32, int32, string) uintptr { dialogs++; return 7 },
		addButton: func(uintptr, string, int32) uintptr { return 1 },
	}
	m.enable(g, 1, 2, page)
	if !enabled || request(2, 0, 0) != 0 {
		t.Fatal("expected capture enabled with unrelated permissions untouched")
	}
	request(2, 2, 0) // video
	request(2, 3, 0) // audio + video
	request(3, 1, 0) // different view
	current = "http://127.0.0.1:14522/"
	request(2, 1, 0)
	if dialogs != 0 || denied != 4 || allowed != 0 {
		t.Fatal("prompted for an unrelated page or device")
	}
	for i, response := range []int32{-6, -3, -3} {
		current = page
		if request(2, 1, 0) != 1 || pending != 1 || refs != 1 || allowed != 0 {
			t.Fatal("expected a pending decision")
		}
		if i == 1 {
			current = page + "html-preview"
		}
		answer(7, uintptr(response), pending)
	}
	if allowed != 1 || dialogs != 3 || denied != 6 || refs != 0 {
		t.Fatalf("allowed %d dialogs %d denied %d pending %d", allowed, dialogs, denied, refs)
	}
}
