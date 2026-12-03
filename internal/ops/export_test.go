package ops

import "io"

// Normalize normalises a manifest the way Diff does, with a redactor of its
// own.
func Normalize(manifests ...string) []string {
	r := newRedactor()
	out := make([]string, 0, len(manifests))

	for _, m := range manifests {
		out = append(out, r.normalize(m))
	}

	return out
}

// RandomString is randomString, for tests.
func RandomString(random io.Reader, alphabet string, n int) (string, error) {
	return randomString(random, alphabet, n)
}
