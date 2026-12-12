package main

import (
	"sync"
	"time"
)

// The native window must stay alive while the page drains its profile writes.
// Only an owner close starts this handshake. Update handoff and failed launches
// never acquire permission to stop the client through a page callback.
const flushWindowScript = `void (async () => {
  try {
    await window.kotelWindowReady;
    await window.messengerFlushPreferences?.();
  } finally {
    window.amWindow("exit-ready");
  }
})();`

// Only the UI thread accesses windowClose. The fallback runs on a timer
// goroutine and can only post a quit event to the UI thread.
type windowClose struct {
	timer  *time.Timer
	finish func()
}

func (c *windowClose) start(eval func(string), postQuit func()) {
	if c.finish != nil {
		return
	}
	c.finish = sync.OnceFunc(postQuit)
	// A failed renderer cannot veto explicit quit. This bound is not evidence
	// that a save completed or that any worker stopped.
	c.timer = time.AfterFunc(5*time.Second, c.finish)
	eval(flushWindowScript)
}

func (c *windowClose) ready() {
	if c.finish != nil {
		c.timer.Stop()
		c.finish()
	}
}

func (c *windowClose) stop() {
	if c.timer != nil {
		c.timer.Stop()
	}
}
