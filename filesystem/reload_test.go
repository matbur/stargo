package filesystem_test

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/matbur/stargo/filesystem"
)

func asString(data []byte) (string, error) {
	return string(data), nil
}

func rewrite(t *testing.T, path, content string, modTime time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func TestReloadOnChangeCaches(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	path := writeFile(t, root, "page.html", "one")

	calls := 0
	loader := filesystem.ReloadOnChange(root, "page.html", func(data []byte) (string, error) {
		calls++
		return string(data), nil
	})

	first, err := loader.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	second, err := loader.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if first != "one" || second != "one" {
		t.Fatalf("Load() = %q, %q", first, second)
	}
	if calls != 1 {
		t.Fatalf("parse calls = %d, want 1", calls)
	}

	rewrite(t, path, "two", time.Now().Add(time.Minute))
	third, err := loader.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if third != "two" {
		t.Fatalf("Load() after change = %q, want two", third)
	}
	if calls != 2 {
		t.Fatalf("parse calls = %d, want 2", calls)
	}
}

func TestReloadOnChangeRetriesParseFailure(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	path := writeFile(t, root, "page.html", "good")

	failing := false
	loader := filesystem.ReloadOnChange(root, "page.html", func(data []byte) (string, error) {
		if failing {
			return "", errors.New("bad template")
		}
		return string(data), nil
	})

	first, err := loader.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if first != "good" {
		t.Fatalf("Load() = %q", first)
	}

	failing = true
	rewrite(t, path, "broken", time.Now().Add(time.Minute))
	if _, err := loader.Load(); err == nil {
		t.Fatal("Load() after a parse failure returned no error")
	}
	if _, err := loader.Load(); err == nil {
		t.Fatal("Load() retried but returned no error")
	}

	failing = false
	rewrite(t, path, "fixed", time.Now().Add(2*time.Minute))
	fixed, err := loader.Load()
	if err != nil {
		t.Fatalf("Load() after fix error = %v", err)
	}
	if fixed != "fixed" {
		t.Fatalf("Load() after fix = %q", fixed)
	}
}

func TestReloadOnChangeConcurrent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, root, "page.html", "shared")
	loader := filesystem.ReloadOnChange(root, "page.html", asString)

	var wait sync.WaitGroup
	errorsFound := make(chan error, 32)
	for range 32 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			value, err := loader.Load()
			if err != nil {
				errorsFound <- err
				return
			}
			if value != "shared" {
				errorsFound <- errors.New("unexpected value: " + value)
			}
		}()
	}
	wait.Wait()
	close(errorsFound)
	for err := range errorsFound {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestReloadOnChangeErrors(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	loader := filesystem.ReloadOnChange(root, "missing.html", asString)
	if _, err := loader.Load(); !errors.Is(err, filesystem.ErrNotFound) {
		t.Fatalf("Load() error = %v, want ErrNotFound", err)
	}
}

func TestReloadOnChangeNilParsePanics(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("nil parse function was accepted")
		}
	}()
	filesystem.ReloadOnChange[string](t.TempDir(), "page.html", nil)
}
