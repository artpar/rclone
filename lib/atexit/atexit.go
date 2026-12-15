// Package atexit provides handling for functions you want called when
// the process owner shuts down. Embedded use installs no signal handler.
//
// You should also make sure you call Run in the normal exit path.
package atexit

import (
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"

	"github.com/artpar/rclone/fs"
)

var (
	fns           = make(map[FnHandle]bool)
	fnsMutex      sync.Mutex
	processMu     sync.Mutex
	processExit   func(int)
	exitChan      chan os.Signal
	ignoreSignals bool
	exitOnce      sync.Once
	signalled     atomic.Int32
	runCalled     atomic.Int32
)

// FnHandle is the type of the handle returned by function `Register`
// that can be used to unregister an at-exit function
type FnHandle *func()

// Register a function to be called on exit.
// Returns a handle which can be used to unregister the function with `Unregister`.
func Register(fn func()) FnHandle {
	if running() {
		return nil
	}
	fnsMutex.Lock()
	defer fnsMutex.Unlock()
	if running() {
		return nil
	}
	fns[&fn] = true
	return &fn
}

// SetProcessExit lets the standalone program own process exit and its signals.
// Only the executable entry point should register an exit function.
func SetProcessExit(exit func(int)) {
	processMu.Lock()
	defer processMu.Unlock()
	processExit = exit
	if exit == nil || ignoreSignals || exitChan != nil {
		return
	}
	ch := make(chan os.Signal, 1)
	exitChan = ch
	signal.Notify(ch, exitSignals...)
	go func() {
		sig, ok := <-ch
		if !ok {
			return
		}
		signal.Stop(ch)
		signalled.Store(1)
		fs.Infof(nil, "Signal received: %s", sig)
		RequestProcessExit(exitCode(sig), 0)
	}()
}

// ProcessExitEnabled reports whether the process owner installed an exit function.
func ProcessExitEnabled() bool {
	processMu.Lock()
	defer processMu.Unlock()
	return processExit != nil
}

// RequestProcessExit runs callbacks and invokes the executable's exit function.
// It returns false when rclone is embedded and no process owner is registered.
func RequestProcessExit(code int, delay time.Duration) bool {
	processMu.Lock()
	exit := processExit
	processMu.Unlock()
	if exit == nil {
		return false
	}
	finish := func() {
		Run()
		exit(code)
	}
	if delay > 0 {
		time.AfterFunc(delay, finish)
	} else {
		finish()
	}
	return true
}

// Signalled returns true if an exit signal has been received
func Signalled() bool {
	return signalled.Load() != 0
}

// running returns true if run has been called
func running() bool {
	return runCalled.Load() != 0
}

// Unregister a function using the handle returned by `Register`
func Unregister(handle FnHandle) {
	if running() {
		return
	}
	fnsMutex.Lock()
	defer fnsMutex.Unlock()
	delete(fns, handle)
}

// IgnoreSignals disables the signal handler and prevents Run from being executed automatically
func IgnoreSignals() {
	processMu.Lock()
	defer processMu.Unlock()
	ignoreSignals = true
	if exitChan != nil {
		signal.Stop(exitChan)
		close(exitChan)
		exitChan = nil
	}
}

// Run all the at exit functions if they haven't been run already
func Run() {
	runCalled.Store(1)
	// Take the lock here (not inside the exitOnce) so we wait
	// until the exit handlers have run before any calls to Run()
	// return.
	fnsMutex.Lock()
	defer fnsMutex.Unlock()
	exitOnce.Do(func() {
		for fnHandle := range fns {
			(*fnHandle)()
		}
	})
}

// OnError registers fn with atexit and returns a function which
// runs fn() if *perr != nil and deregisters fn
//
// It should be used in a defer statement normally so
//
//	defer OnError(&err, cancelFunc)()
//
// So cancelFunc will be run if the function exits with an error or
// at exit.
//
// cancelFunc will only be run once.
func OnError(perr *error, fn func()) func() {
	var once sync.Once
	onceFn := func() {
		once.Do(fn)
	}
	handle := Register(onceFn)
	return func() {
		defer Unregister(handle)
		if *perr != nil {
			onceFn()
		}
	}

}
