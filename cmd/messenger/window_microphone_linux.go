//go:build linux

package main

import (
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

// WebKitGTK defaults to denying capture. The microphone is optional so
// older installations can still open the main window without these APIs.
type gtkMicrophone struct {
	settings    func(view uintptr) uintptr
	mediaStream func(settings uintptr, enabled bool)
	uri         func(view uintptr) string
	mediaType   func() uintptr
	isType      func(object, kind uintptr) bool
	property    func(object uintptr, name string, value unsafe.Pointer)
	boolean     func(value unsafe.Pointer) bool
	ref         func(object uintptr) uintptr
	unref       func(object uintptr)
	allow       func(request uintptr)
	deny        func(request uintptr)
	dialog      func(parent uintptr, flags, kind, buttons int32, message string) uintptr
	addButton   func(dialog uintptr, label string, response int32) uintptr
}

func loadGTKMicrophone(gtk, webkit uintptr) *gtkMicrophone {
	m := &gtkMicrophone{}
	for _, f := range []struct {
		fn   any
		lib  uintptr
		name string
	}{
		{&m.settings, webkit, "webkit_web_view_get_settings"},
		{&m.mediaStream, webkit, "webkit_settings_set_enable_media_stream"},
		{&m.uri, webkit, "webkit_web_view_get_uri"},
		{&m.mediaType, webkit, "webkit_user_media_permission_request_get_type"},
		{&m.allow, webkit, "webkit_permission_request_allow"},
		{&m.deny, webkit, "webkit_permission_request_deny"},
		{&m.isType, gtk, "g_type_check_instance_is_a"},
		{&m.property, gtk, "g_object_get_property"},
		{&m.boolean, gtk, "g_value_get_boolean"},
		{&m.ref, gtk, "g_object_ref"},
		{&m.unref, gtk, "g_object_unref"},
		{&m.dialog, gtk, "gtk_message_dialog_new"},
		{&m.addButton, gtk, "gtk_dialog_add_button"},
	} {
		addr, err := purego.Dlsym(f.lib, f.name)
		if err != nil {
			return nil
		}
		purego.RegisterFunc(f.fn, addr)
	}
	return m
}

func (m *gtkMicrophone) audioOnly(g *gtkAPI, request uintptr) bool {
	device := func(name string) bool {
		var value [3]uint64 // GValue for a boolean, no allocated payload.
		p := unsafe.Pointer(&value[0])
		g.valueInit(p, gTypeBoolean)
		m.property(request, name, p)
		return m.boolean(p)
	}
	return device("is-for-audio-device") && !device("is-for-video-device")
}

func (m *gtkMicrophone) enable(g *gtkAPI, win, view uintptr, page string) {
	if page == "" {
		return
	}
	const (
		modalDestroyWithParent = 1 | 2
		question               = 2
		noButtons              = 0
		accept                 = -3
		cancel                 = -6
	)
	// Install callbacks once per window, rather than once per recording.
	// Keep the request alive until the dialog closes, including shutdown
	// without a response. WebKit denies an unanswered request on release.
	current := func() bool {
		if gtkState.closing || gtkState.quitting {
			return false
		}
		address, _, _ := strings.Cut(m.uri(view), "#")
		return address == page
	}
	release := purego.NewCallback(func(request, closure uintptr) uintptr {
		m.unref(request)
		return 0
	})
	response := purego.NewCallback(func(dialog, result, request uintptr) uintptr {
		if int32(result) == accept && current() {
			m.allow(request)
		} else {
			m.deny(request)
		}
		g.destroy(dialog)
		return 0
	})
	permission := purego.NewCallback(func(source, request, data uintptr) uintptr {
		if !m.isType(request, m.mediaType()) {
			return 0 // keep WebKit's default for unrelated permissions
		}
		if source != view || !current() || !m.audioOnly(g, request) {
			m.deny(request)
			return 1
		}
		dialog := m.dialog(win, modalDestroyWithParent, question, noButtons, "Разрешить Котлу использовать микрофон для диктовки?")
		if dialog == 0 {
			m.deny(request)
			return 1
		}
		m.addButton(dialog, "Отмена", cancel)
		m.addButton(dialog, "Разрешить", accept)
		g.signalConnect(dialog, "response", response, m.ref(request), release, 0)
		g.showAll(dialog)
		return 1
	})
	g.signalConnect(view, "permission-request", permission, 0, 0, 0)
	m.mediaStream(m.settings(view), true)
}
