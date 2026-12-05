// Package watch reports debounced filesystem changes.
package watch

import (
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const debounce = 120 * time.Millisecond

// Watcher watches directories and batches change events.
type Watcher struct {
	w    *fsnotify.Watcher
	C    chan map[string]bool // changed paths
	mu   sync.Mutex
	dirs map[string]bool
}

// New starts a watcher.
func New() (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{w: fw, C: make(chan map[string]bool, 1), dirs: map[string]bool{}}
	go w.loop()
	return w, nil
}

// Add watches dir (non-recursively). Duplicate adds are ignored.
func (w *Watcher) Add(dir string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dirs[dir] || len(w.dirs) >= 2000 {
		return
	}
	if w.w.Add(dir) == nil {
		w.dirs[dir] = true
	}
}

// Close stops the watcher.
func (w *Watcher) Close() { _ = w.w.Close() }

func (w *Watcher) loop() {
	var (
		pending = map[string]bool{}
		timer   *time.Timer
		fire    <-chan time.Time
	)
	for {
		select {
		case ev, ok := <-w.w.Events:
			if !ok {
				return
			}
			if ev.Op == fsnotify.Chmod {
				continue
			}
			pending[ev.Name] = true
			if timer == nil {
				timer = time.NewTimer(debounce)
			} else {
				timer.Reset(debounce)
			}
			fire = timer.C
		case <-fire:
			fire = nil
			batch := pending
			pending = map[string]bool{}
			select {
			case w.C <- batch:
			default:
				// Receiver is busy; merge into whatever is queued next time.
				for k := range batch {
					pending[k] = true
				}
				timer.Reset(debounce)
				fire = timer.C
			}
		case _, ok := <-w.w.Errors:
			if !ok {
				return
			}
		}
	}
}
