package filesystem_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matbur/stargo/filesystem"
)

func writeFile(t *testing.T, root, name, content string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestLoad(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, root, "views/index.html", "<h1>Hello</h1>")

	data, err := filesystem.Load(root, "views/index.html")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if string(data) != "<h1>Hello</h1>" {
		t.Fatalf("Load() = %q", data)
	}
}

func TestLoadCleansName(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, root, "views/index.html", "page")

	data, err := filesystem.Load(root, "views/../views/index.html")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if string(data) != "page" {
		t.Fatalf("Load() = %q", data)
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, root, "app.css", "body{color:red}")

	file, err := filesystem.Open(root, "app.css")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = file.Close() }()

	buffer := make([]byte, 5)
	if _, err := file.Read(buffer); err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(buffer) != "body{" {
		t.Fatalf("Read() = %q", buffer)
	}
}

func TestPath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	want := writeFile(t, root, "app.css", "body{}")

	got, err := filesystem.Path(root, "app.css")
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("Path() = %q, want an absolute path", got)
	}
	resolvedWant, err := filepath.EvalSymlinks(want)
	if err != nil {
		t.Fatalf("EvalSymlinks() error = %v", err)
	}
	if got != resolvedWant {
		t.Fatalf("Path() = %q, want %q", got, resolvedWant)
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, root, "app.css", "body{}")
	outside := t.TempDir()
	writeFile(t, outside, "secret.txt", "secret")

	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "escape")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "app.css"), filepath.Join(root, "alias")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	cases := []struct {
		name string
		root string
		file string
		want error
	}{
		{"traversal", root, "../secret.txt", filesystem.ErrOutsideRoot},
		{"nested traversal", root, "views/../../secret.txt", filesystem.ErrOutsideRoot},
		{"absolute", root, "/etc/passwd", filesystem.ErrOutsideRoot},
		{"nul", root, "app\x00.css", filesystem.ErrOutsideRoot},
		{"symlink escape", root, "escape", filesystem.ErrOutsideRoot},
		{"missing", root, "missing.css", filesystem.ErrNotFound},
		{"empty", root, "", filesystem.ErrNotFound},
		{"missing root", filepath.Join(root, "nope"), "app.css", filesystem.ErrNotFound},
		{"file root", notDir, "app.css", filesystem.ErrNotReadable},
		{"directory", root, ".", filesystem.ErrNotReadable},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if _, err := filesystem.Load(test.root, test.file); !errors.Is(err, test.want) {
				t.Fatalf("Load(%q, %q) error = %v, want %v", test.root, test.file, err, test.want)
			}
		})
	}

	if _, err := filesystem.Load(root, "alias"); err != nil {
		t.Fatalf("symlink inside root error = %v", err)
	}
}

func TestUnreadable(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root can read mode 000 files")
	}
	root := t.TempDir()
	path := writeFile(t, root, "secret.txt", "secret")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	if _, err := filesystem.Load(root, "secret.txt"); !errors.Is(err, filesystem.ErrNotReadable) {
		t.Fatalf("Load() error = %v, want ErrNotReadable", err)
	}
}

func TestErrorMessagesNameThePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	_, err := filesystem.Load(root, "../secret.txt")
	if err == nil || !strings.Contains(err.Error(), "../secret.txt") {
		t.Fatalf("error = %v, want the offending name", err)
	}
}
