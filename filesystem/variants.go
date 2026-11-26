package filesystem

import "strings"

type variant struct {
	encoding string
	suffix   string
}

// variants is ordered by server preference.
var variants = []variant{
	{encoding: "br", suffix: ".br"},
	{encoding: "zstd", suffix: ".zst"},
	{encoding: "gzip", suffix: ".gz"},
}

// VariantName returns the precompressed sibling name for name and encoding,
// such as app.css.br for app.css with brotli. It reports false for an
// encoding other than brotli, zstd, or gzip.
func VariantName(name, encoding string) (string, bool) {
	for _, v := range variants {
		if v.encoding == encoding {
			return name + v.suffix, true
		}
	}
	return "", false
}

// VariantEncoding reports whether name is a precompressed sibling and returns
// its encoding and identity name, such as zstd and app.css for app.css.zst.
func VariantEncoding(name string) (encoding, base string, ok bool) {
	for _, v := range variants {
		if strings.HasSuffix(name, v.suffix) {
			return v.encoding, strings.TrimSuffix(name, v.suffix), true
		}
	}
	return "", "", false
}

// Variants returns the precompressed encodings that have a readable sibling
// for name, ordered brotli, zstd, gzip. Missing or unreadable siblings are
// skipped; errors from the root or the identity name are returned.
func Variants(root, name string) ([]string, error) {
	resolvedRoot, err := resolveRoot(root)
	if err != nil {
		return nil, err
	}
	if err := checkName(name); err != nil {
		return nil, err
	}

	found := make([]string, 0, len(variants))
	for _, v := range variants {
		file, err := openIn(resolvedRoot, name+v.suffix)
		if err != nil {
			continue
		}
		_ = file.Close()
		found = append(found, v.encoding)
	}
	return found, nil
}
