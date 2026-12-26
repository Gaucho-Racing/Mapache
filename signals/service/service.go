package service

import (
	"errors"
	"fmt"
)

var (
	ErrUnknownUniversal = errors.New("unknown universal signal")
	ErrArchived         = errors.New("this vehicle is archived")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}
