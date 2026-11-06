package scan

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
)

// ErrLocked is returned by Lock when another scan holds the lock.
var ErrLocked = errors.New("another scan is running")

// Lock takes an exclusive, non-blocking flock on path (created if missing).
// It returns ErrLocked when another process (or open file) holds it. The
// returned unlock releases the lock and closes the file; it is safe to call
// more than once.
func Lock(path string) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("scan: open lock %s: %w", path, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("scan: lock %s: %w", path, err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			f.Close()
		})
	}, nil
}
