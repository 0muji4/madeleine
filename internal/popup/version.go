package popup

import (
	"database/sql/driver"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

// Version is an app version made of numbers separated by dots, such as 3.10.0.
// Versions that differ only in trailing zeros, such as 3.2 and 3.2.0, are the same version.
type Version struct {
	// numbers have no trailing zeros after the first number, so that PostgreSQL compares arrays of them as versions.
	numbers []int32
}

// ParseVersion returns the version s. It returns false if s has characters other than numbers separated by dots, such as 3.2.0-beta.
func ParseVersion(s string) (Version, bool) {
	var numbers []int32
	for part := range strings.SplitSeq(s, ".") {
		n, err := strconv.ParseUint(part, 10, 31)
		if err != nil {
			return Version{}, false
		}
		numbers = append(numbers, int32(n))
	}
	for len(numbers) > 1 && numbers[len(numbers)-1] == 0 {
		numbers = numbers[:len(numbers)-1]
	}
	return Version{numbers: numbers}, true
}

// Compare returns a negative number if v is earlier than w, 0 if they are the same version, and a positive number if v is later.
func (v Version) Compare(w Version) int {
	return slices.Compare(v.numbers, w.numbers)
}

// String returns the version without trailing zeros, such as 3.2 for 3.2.0.
func (v Version) String() string {
	parts := make([]string, len(v.numbers))
	for i, n := range v.numbers {
		parts[i] = strconv.Itoa(int(n))
	}
	return strings.Join(parts, ".")
}

// Value stores v in an int[] column.
func (v Version) Value() (driver.Value, error) {
	return v.numbers, nil
}

// ScanText reads v from the numbers of an int[] column joined by dots.
func (v *Version) ScanText(t pgtype.Text) error {
	parsed, ok := ParseVersion(t.String)
	if !ok {
		return fmt.Errorf("%q is not a version", t.String)
	}
	*v = parsed
	return nil
}
