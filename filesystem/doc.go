// Package filesystem loads files from a root directory with path containment,
// change-aware reloading, and precompressed variant lookup.
//
// Every name is resolved relative to a root, cleaned, and checked after
// symlinks are resolved, so a request cannot read a file outside the root.
// Errors distinguish a path outside the root, a missing file, and a file that
// exists but cannot be read.
package filesystem
