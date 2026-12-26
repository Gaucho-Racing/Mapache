// Package signal is the contract for the ClickHouse signal table, shared by
// every path that writes readings so they all enforce the same rules.
package signal

import (
	"errors"
	"math"
	"regexp"
	"time"
)

const MaxNameLength = 128

// MaxFutureSkew bounds how far ahead of the server clock a reading may be, so
// a device with a broken clock cannot write readings years into the future.
const MaxFutureSkew = 24 * time.Hour

var Floor = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

var namePattern = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)*$`)

var (
	ErrNameMissing  = errors.New("name is required")
	ErrNameTooLong  = errors.New("name is longer than 128 characters")
	ErrNameFormat   = errors.New("name must be lowercase dotted segments of a-z, 0-9 and _")
	ErrNameReserved = errors.New("names starting with mapache. are reserved for universal signals")
	ErrTSMissing    = errors.New("ts is required")
	ErrTSTooOld     = errors.New("ts is before 2000")
	ErrTSInFuture   = errors.New("ts is more than a day ahead of the server clock")
	ErrValueMissing = errors.New("value is required")
	ErrValueFinite  = errors.New("value must be a finite number")
)

func ValidateName(name string) error {
	switch {
	case name == "":
		return ErrNameMissing
	case len(name) > MaxNameLength:
		return ErrNameTooLong
	case !namePattern.MatchString(name):
		return ErrNameFormat
	case IsUniversal(name):
		return ErrNameReserved
	}
	return nil
}

// ValidateTS takes ts in Unix microseconds, the table's precision.
func ValidateTS(ts int64, now time.Time) error {
	t := time.UnixMicro(ts)
	switch {
	case t.Before(Floor):
		return ErrTSTooOld
	case t.After(now.Add(MaxFutureSkew)):
		return ErrTSInFuture
	}
	return nil
}

func ValidateValue(value float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return ErrValueFinite
	}
	return nil
}
