// Package userproperty receives the values of user properties that specify user IDs:
// from the servers of the website and the app as JSON, and from marketers as CSV files.
package userproperty

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Value is the value of a user property of the user with a user ID.
type Value struct {
	UserID string
	Name   string
	// Value is a string, a float64 or a time.Time, or nil to clear the value.
	Value any
}

// Store stores the values of user properties.
type Store interface {
	// AcceptUserPropertyNames accepts names as the names of user properties, in addition to the names accepted before.
	// If more than MaxNames names would be accepted, it accepts none of names and returns a *NamesError.
	AcceptUserPropertyNames(ctx context.Context, names []string) error
	// SetUserPropertiesByUserID stores values, whose names are already accepted, as set at setAt in one transaction,
	// except those of which a value set later is stored.
	// When values has two values of the same name for the same user ID, it stores the last one.
	SetUserPropertiesByUserID(ctx context.Context, values []Value, setAt time.Time) error
}

// MaxNames is the number of names of user properties that the delivery server accepts.
const MaxNames = 25

// NamesError is the error for names beyond the MaxNames names that the delivery server accepts.
type NamesError struct {
	Names []string
}

func (e *NamesError) Error() string {
	return fmt.Sprintf("the delivery server accepts up to %d names of user properties, and has no room for %s", MaxNames, strings.Join(e.Names, ", "))
}

var namePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

// CheckName returns an error if name cannot be the name of a user property.
func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return errors.New("the name does not start with a letter followed by up to 39 letters, digits and underscores")
	}
	return nil
}

// maxStringLength is the maximum number of characters of a string value.
const maxStringLength = 100

// CheckValue returns an error if value, which is nil, a string, a float64 or a time.Time, cannot be the value of a user property.
func CheckValue(value any) error {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		if utf8.RuneCountInString(v) > maxStringLength {
			return fmt.Errorf("the string is longer than %d characters", maxStringLength)
		}
		return checkText(v)
	case float64:
		// NaN and infinities would compare as greater than every number in conditions.
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("the number is out of range")
		}
		return nil
	case time.Time:
		// Times in JSON have four digits for the year, and PostgreSQL accepts more.
		if year := v.UTC().Year(); year < 1 || year > 9999 {
			return errors.New("the time is out of range")
		}
		return nil
	default:
		return errors.New("the value is not a string, a number or a time")
	}
}

// maxUserIDLength is the maximum number of characters of a user ID.
// PostgreSQL cannot add a key longer than about 2,700 bytes to an index, and one such user ID would make the whole transaction fail.
const maxUserIDLength = 256

// checkUserID returns an error if id cannot be a user ID.
func checkUserID(id string) error {
	if id == "" {
		return errors.New("the user ID is empty")
	}
	if utf8.RuneCountInString(id) > maxUserIDLength {
		return fmt.Errorf("the user ID is longer than %d characters", maxUserIDLength)
	}
	return checkText(id)
}

// checkText returns an error if PostgreSQL cannot store s as text.
func checkText(s string) error {
	if !utf8.ValidString(s) {
		return errors.New("the text is not UTF-8")
	}
	if strings.ContainsRune(s, 0) {
		return errors.New("the text contains a NUL character")
	}
	return nil
}
