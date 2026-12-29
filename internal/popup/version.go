package popup

import (
	"slices"
	"strconv"
	"strings"
)

// version is an app version, such as 3.10.0, as its numbers without trailing zeros after the first number.
// Versions that differ only in trailing zeros, such as 3.2 and 3.2.0, are the same version.
type version []uint64

// parseVersion returns the version s. It returns false if s has characters other than numbers separated by dots, such as 3.2.0-beta.
func parseVersion(s string) (version, bool) {
	var v version
	for part := range strings.SplitSeq(s, ".") {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil, false
		}
		v = append(v, n)
	}
	for len(v) > 1 && v[len(v)-1] == 0 {
		v = v[:len(v)-1]
	}
	return v, true
}

// compare returns a negative number if v is earlier than w, 0 if they are the same version, and a positive number if v is later.
func (v version) compare(w version) int {
	return slices.Compare(v, w)
}
