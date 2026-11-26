package filesystem

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// Reloader caches a parsed file value and reloads it when the file changes.
// It is safe for concurrent use.
type Reloader[T any] struct {
	root  string
	name  string
	parse func([]byte) (T, error)

	mu      sync.Mutex
	loaded  bool
	modTime time.Time
	size    int64
	value   T
}

// ReloadOnChange returns a loader that reads name under root and passes its
// bytes to parse. The parsed value is cached until the file's modification
// time or size changes, so steady-state calls do no parsing work.
//
// A read or parse failure is returned and retried on the next call instead of
// serving the previous value. parse must not be nil.
func ReloadOnChange[T any](root, name string, parse func([]byte) (T, error)) *Reloader[T] {
	if parse == nil {
		panic("filesystem: nil parse function")
	}
	return &Reloader[T]{root: root, name: name, parse: parse}
}

// Load returns the cached value, reloading the file first when it changed.
func (r *Reloader[T]) Load() (T, error) {
	var zero T

	r.mu.Lock()
	defer r.mu.Unlock()

	resolvedRoot, err := resolveRoot(r.root)
	if err != nil {
		r.loaded = false
		return zero, err
	}
	path, err := resolveIn(resolvedRoot, r.name)
	if err != nil {
		r.loaded = false
		return zero, err
	}

	info, err := os.Stat(path)
	if err != nil {
		r.loaded = false
		return zero, wrapError(r.name, err)
	}
	if info.IsDir() {
		r.loaded = false
		return zero, fmt.Errorf("%w: %s is a directory", ErrNotReadable, r.name)
	}
	if r.loaded && info.ModTime().Equal(r.modTime) && info.Size() == r.size {
		return r.value, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		r.loaded = false
		return zero, wrapError(r.name, err)
	}
	value, err := r.parse(data)
	if err != nil {
		r.loaded = false
		return zero, fmt.Errorf("filesystem: parse %s: %w", r.name, err)
	}

	r.value = value
	r.modTime = info.ModTime()
	r.size = info.Size()
	r.loaded = true
	return value, nil
}
