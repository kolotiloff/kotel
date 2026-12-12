package main

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestCloseWaitsForWindowAndOnlyQuitsOnce(t *testing.T) {
	var closing windowClose
	var requests int
	var quits atomic.Int32
	eval := func(script string) {
		if script != flushWindowScript {
			t.Fatal("unexpected close script")
		}
		requests++
	}
	post := func() { quits.Add(1) }
	closing.ready() // An unsolicited response cannot close a window.
	closing.start(eval, post)
	defer closing.stop()
	closing.start(eval, post)
	if requests != 1 || quits.Load() != 0 {
		t.Fatal(requests, quits.Load())
	}
	// The timeout and page callback can arrive together.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); closing.finish() }()
	closing.ready()
	wg.Wait()
	closing.ready()
	if quits.Load() != 1 {
		t.Fatal(quits.Load())
	}
}

func TestWindowCloseAcknowledgement(t *testing.T) {
	var closing windowClose
	quit := false
	closing.start(func(string) {}, func() { quit = true })
	defer closing.stop()
	if quit {
		t.Fatal("closed before settings were written")
	}
	closing.ready()
	if !quit {
		t.Fatal("close did not resume")
	}
}
