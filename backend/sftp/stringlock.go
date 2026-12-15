//go:build !plan9

package sftp

import (
	"fmt"
	"sync"
)

// stringLock locks for string IDs passed in
type stringLock struct {
	mu    sync.Mutex               // mutex to protect below
	locks map[string]chan struct{} // map of locks
}

// newStringLock creates a stringLock
func newStringLock() *stringLock {
	return &stringLock{
		locks: make(map[string]chan struct{}),
	}
}

// Lock locks on the id passed in
func (l *stringLock) Lock(ID string) {
	l.mu.Lock()
	for {
		ch, ok := l.locks[ID]
		if !ok {
			break
		}
		// Wait for the channel to be closed
		l.mu.Unlock()
		// fs.Logf(nil, "Waiting for stringLock on %q", ID)
		<-ch
		l.mu.Lock()
	}
	l.locks[ID] = make(chan struct{})
	l.mu.Unlock()
}

// Unlock unlocks the ID or returns an error if it is not locked.
func (l *stringLock) Unlock(ID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	ch, ok := l.locks[ID]
	if !ok {
		return fmt.Errorf("cannot unlock %q before locking it", ID)
	}
	close(ch)
	delete(l.locks, ID)
	return nil
}
