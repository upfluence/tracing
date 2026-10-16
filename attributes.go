package tracing

import (
	"slices"

	"github.com/upfluence/tracing/record"
)

// mergeAttributes appends the valid attributes of srcs to dst. When a key is
// already present its value is replaced, the last value wins.
func mergeAttributes(dst []record.Attribute, srcs ...record.Attribute) []record.Attribute {
	for _, a := range srcs {
		if !a.IsValid() {
			continue
		}

		i := slices.IndexFunc(
			dst,
			func(e record.Attribute) bool { return e.Key == a.Key },
		)

		if i >= 0 {
			dst[i] = a

			continue
		}

		dst = append(dst, a)
	}

	return dst
}
