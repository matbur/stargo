package filesystem

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrOutsideRoot reports a name that resolves outside its root.
	ErrOutsideRoot = errors.New("filesystem: path outside root")
	// ErrNotFound reports a file that does not exist under its root.
	ErrNotFound = errors.New("filesystem: file not found")
	// ErrNotReadable reports a file that exists but cannot be read as a file,
	// such as a directory or a file without read permission.
	ErrNotReadable = errors.New("filesystem: file not readable")
)

// Path resolves name under root and returns the absolute path of the existing
// file. Symlinks are resolved and must stay inside root.
func Path(root, name string) (string, error) {
	resolvedRoot, err := resolveRoot(root)
	if err != nil {
		return "", err
	}
	return resolveIn(resolvedRoot, name)
}

// Load reads name under root and returns its contents.
func Load(root, name string) ([]byte, error) {
	file, err := Open(root, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, wrapError(name, err)
	}
	return data, nil
}

// Open opens name under root for reading. The caller closes the file.
func Open(root, name string) (*os.File, error) {
	resolvedRoot, err := resolveRoot(root)
	if err != nil {
		return nil, err
	}
	return openIn(resolvedRoot, name)
}

func openIn(root, name string) (*os.File, error) {
	resolved, err := resolveIn(root, name)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(resolved)
	if err != nil {
		return nil, wrapError(name, err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, wrapError(name, err)
	}
	if info.IsDir() {
		_ = file.Close()
		return nil, fmt.Errorf("%w: %s is a directory", ErrNotReadable, name)
	}
	return file, nil
}

func resolveRoot(root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("%w: root is empty", ErrNotFound)
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("%w: root %s: %v", ErrNotReadable, root, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", wrapError(root, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", wrapError(root, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: root %s is not a directory", ErrNotReadable, root)
	}
	return resolved, nil
}

func resolveIn(root, name string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	joined := filepath.Join(root, filepath.Clean(name))
	if !within(root, joined) {
		return "", fmt.Errorf("%w: %q", ErrOutsideRoot, name)
	}
	resolved, err := filepath.EvalSymlinks(joined)
	if err != nil {
		return "", wrapError(name, err)
	}
	if !within(root, resolved) {
		return "", fmt.Errorf("%w: %q", ErrOutsideRoot, name)
	}
	return resolved, nil
}

func checkName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: empty name", ErrNotFound)
	}
	if strings.ContainsRune(name, 0) {
		return fmt.Errorf("%w: %q", ErrOutsideRoot, name)
	}
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return fmt.Errorf("%w: %q", ErrOutsideRoot, name)
	}
	clean := filepath.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %q", ErrOutsideRoot, name)
	}
	return nil
}

func within(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func wrapError(name string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return fmt.Errorf("%w: %s: %v", ErrNotReadable, name, err)
}
