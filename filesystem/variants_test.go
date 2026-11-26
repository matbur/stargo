package filesystem_test

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/matbur/stargo/filesystem"
)

func TestVariantName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		encoding string
		want     string
		ok       bool
	}{
		{"br", "app.css.br", true},
		{"zstd", "app.css.zst", true},
		{"gzip", "app.css.gz", true},
		{"identity", "", false},
		{"", "", false},
	}
	for _, test := range cases {
		got, ok := filesystem.VariantName("app.css", test.encoding)
		if got != test.want || ok != test.ok {
			t.Errorf("VariantName(%q) = %q, %v; want %q, %v", test.encoding, got, ok, test.want, test.ok)
		}
	}
}

func TestVariantEncoding(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		encoding string
		base     string
		ok       bool
	}{
		{"app.css.br", "br", "app.css", true},
		{"app.css.zst", "zstd", "app.css", true},
		{"app.css.gz", "gzip", "app.css", true},
		{"app.css", "", "", false},
		{"app.css.brotli", "", "", false},
	}
	for _, test := range cases {
		encoding, base, ok := filesystem.VariantEncoding(test.name)
		if encoding != test.encoding || base != test.base || ok != test.ok {
			t.Errorf("VariantEncoding(%q) = %q, %q, %v; want %q, %q, %v",
				test.name, encoding, base, ok, test.encoding, test.base, test.ok)
		}
	}
}

func TestVariants(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, root, "app.css", "body{}")

	encodings, err := filesystem.Variants(root, "app.css")
	if err != nil {
		t.Fatalf("Variants() error = %v", err)
	}
	if len(encodings) != 0 {
		t.Fatalf("Variants() = %v, want none", encodings)
	}

	writeFile(t, root, "app.css.gz", "gzip")
	encodings, err = filesystem.Variants(root, "app.css")
	if err != nil {
		t.Fatalf("Variants() error = %v", err)
	}
	if !reflect.DeepEqual(encodings, []string{"gzip"}) {
		t.Fatalf("Variants() = %v, want [gzip]", encodings)
	}

	writeFile(t, root, "app.css.br", "brotli")
	writeFile(t, root, "app.css.zst", "zstd")
	encodings, err = filesystem.Variants(root, "app.css")
	if err != nil {
		t.Fatalf("Variants() error = %v", err)
	}
	if !reflect.DeepEqual(encodings, []string{"br", "zstd", "gzip"}) {
		t.Fatalf("Variants() = %v, want [br zstd gzip]", encodings)
	}
}

func TestVariantsSkipsUnreadable(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root can read mode 000 files")
	}
	root := t.TempDir()
	writeFile(t, root, "app.css", "body{}")
	path := writeFile(t, root, "app.css.br", "brotli")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	writeFile(t, root, "app.css.gz", "gzip")

	encodings, err := filesystem.Variants(root, "app.css")
	if err != nil {
		t.Fatalf("Variants() error = %v", err)
	}
	if !reflect.DeepEqual(encodings, []string{"gzip"}) {
		t.Fatalf("Variants() = %v, want [gzip]", encodings)
	}
}

func TestVariantsUnsafeName(t *testing.T) {
	t.Parallel()

	if _, err := filesystem.Variants(t.TempDir(), "../app.css"); !errors.Is(err, filesystem.ErrOutsideRoot) {
		t.Fatalf("Variants() error = %v, want ErrOutsideRoot", err)
	}
}
