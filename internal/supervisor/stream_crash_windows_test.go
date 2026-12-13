//go:build windows

package supervisor

import (
	"fmt"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Hold one query-only reference across the child supervisor crash. The new
// supervisor must still open the original job itself to deliver the stop.
func TestStreamCrashWithHeldJob(t *testing.T) {
	checkStreamCrash(t, func(pgid int) {
		name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\AgentMessenger-run-%d", pgid))
		if err != nil {
			t.Fatal(err)
		}
		open := windows.NewLazySystemDLL("kernel32.dll").NewProc("OpenJobObjectW")
		const jobQuery = 0x0004
		handle, _, callErr := open.Call(jobQuery, 0, uintptr(unsafe.Pointer(name)))
		if handle == 0 {
			t.Fatal(callErr)
		}
		t.Cleanup(func() {
			if err := windows.CloseHandle(windows.Handle(handle)); err != nil {
				t.Error(err)
			}
		})
	})
}
